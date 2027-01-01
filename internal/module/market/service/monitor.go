package service

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/pkg/db"
)

func (s *Service) ListTaskRuns(ctx context.Context, q market.RunQuery) ([]*model.TaskRun, int64, error) {
	if q.PageSize == 0 {
		q.PageSize = 20
	}
	return s.runs.List(ctx, q)
}
func (s *Service) GetTaskRun(ctx context.Context, id int64) (*model.TaskRun, []*model.TaskItem, error) {
	row, err := s.runs.FindOneByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	items, err := s.items.Find(ctx, &model.TaskItemFilter{RunID: db.Eq(id)}, db.WithOrder("id", nil))
	return row, items, err
}

func (s *Service) CollectionOverview(ctx context.Context) (market.Overview, error) {
	now := time.Now()
	since := model.TaskDateTime(now.Add(-24 * time.Hour))
	states, err := s.states.Find(ctx, &model.TaskStateFilter{Heartbeat: db.Gte(since)}, db.WithOrder("-heartbeat", nil))
	if err != nil {
		return market.Overview{}, err
	}
	runs, err := s.runs.Find(ctx, &model.TaskRunFilter{Started: db.Gte(since)}, db.WithWhere("trigger_type <> ?", "manual"), db.WithOrder("scheduled", nil))
	if err != nil {
		return market.Overview{}, err
	}
	return overview(now, states, runs), nil
}

const minuteMS int64 = 60000

func overview(now time.Time, states []*model.TaskState, runs []*model.TaskRun) market.Overview {
	o := market.Overview{Now: now.UnixMilli()}
	y, m, d := now.In(beijing).Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, beijing).UnixMilli()
	type key struct{ instance, task string }
	grouped := map[key][]*model.TaskRun{}
	for _, r := range runs {
		k := key{r.Instance, r.Task}
		grouped[k] = append(grouped[k], r)
		if r.Task == "minutes" {
			if r.Started.UnixMilli() >= midnight {
				o.Today++
			}
			o.Success += r.Succeeded
			o.Attempts += r.Succeeded + r.Failed + r.Empty
		}
	}
	for _, state := range states {
		if model.TaskMillis(state.LastError) > o.Now-60*minuteMS {
			o.Incomplete = true
		}
		for _, task := range []string{"minutes", "settlement"} {
			rows := grouped[key{state.Instance, task}]
			line := market.ScheduleStatus{Instance: state.Instance, Task: task, Heartbeat: model.TaskMillis(state.Heartbeat), Status: "normal"}
			disabled := task == "minutes" && !state.Enabled
			end := o.Now
			if state.Stopped || o.Now-line.Heartbeat > 2*minuteMS {
				end = line.Heartbeat
			}
			if disabled {
				line.Status = "disabled"
			} else if state.Stopped {
				line.Status = "stopped"
			} else if end < o.Now {
				line.Status = "offline"
			}
			// Use the actual ticker phase. Never extrapolate across process lifetimes.
			boot := state.Boot.UnixMilli()
			anchor := boot
			for _, r := range rows {
				if r.TriggerType == "timer" {
					anchor = r.Scheduled.UnixMilli()
					break
				}
			}
			offset := (o.Now - anchor) % minuteMS
			lastSlot := o.Now - offset
			if !disabled && line.Status == "normal" {
				line.Next = lastSlot + minuteMS
			}
			slots := map[int64]*model.TaskRun{}
			for _, r := range rows {
				slots[(lastSlot-r.Scheduled.UnixMilli()+minuteMS/2)/minuteMS] = r
				line.Last = r
				if r.Status == "success" {
					line.LastSuccess = model.TaskMillis(r.Finished)
				}
			}
			// Give the runner a short grace period to persist the start record.
			for i := int64(1440); i >= 0; i-- {
				at := lastSlot - i*minuteMS
				r := slots[i]
				if r == nil {
					status := "unknown"
					if !disabled && at >= boot+minuteMS-1000 && at <= end-5000 {
						status = "missed"
						if task == "minutes" && at >= midnight {
							o.Missed++
						}
						if i < 2 && line.Status == "normal" {
							line.Status = "late"
						}
					}
					r = &model.TaskRun{Scheduled: time.UnixMilli(at), Status: status}
				}
				if i < 60 {
					line.Timeline = append(line.Timeline, r)
				}
			}
			if line.Status == "normal" || line.Status == "late" {
				if r := line.Last; r != nil && r.Status == "running" {
					line.Status = "running"
					if o.Now-r.Started.UnixMilli() > minuteMS {
						line.Status = "timeout"
					}
				}
			}
			if end >= o.Now-60*minuteMS || len(o.Schedules) < 2 {
				o.Schedules = append(o.Schedules, line)
			}
		}
	}
	return o
}

// statusSeverity ranks collection states from healthy to broken.
var statusSeverity = map[string]int{
	"normal": 0, "closed": 1, "pending": 2, "failed": 3,
	"delayed": 4, "stale": 5, "disabled": 6, "unknown": 7,
}

// StockStatus returns the collection state of every stock in the order
// selected by sortBy. The default order lists healthy stocks first.
func (s *Service) StockStatus(ctx context.Context, sortBy string) ([]market.StockStatus, error) {
	sort, err := market.ParseSort(sortBy, market.SortSymbol, market.SortStatus, market.SortAttempt, market.SortSuccess, market.SortLatest, market.SortFailures)
	if err != nil {
		return nil, err
	}
	hours, err := s.schedules(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.items.StockStats(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	for i := range rows {
		row := &rows[i]
		h, ok := hours[row.ExchangeID]
		switch {
		case !row.CollectionEnabled:
			row.Status = "disabled"
		case !ok:
			row.Status = "unknown"
		default:
			row.Status = h.freshness(now, *row, s.delay, s.stale)
		}
	}
	sortStockStatus(rows, sort)
	return rows, nil
}

// sortStockStatus orders rows by the requested fields and breaks ties by symbol.
func sortStockStatus(rows []market.StockStatus, sort market.Sort) {
	slices.SortStableFunc(rows, func(a, b market.StockStatus) int {
		for _, field := range sort {
			primary := compareStockStatus(a, b, field.Field)
			if field.Descending {
				primary = -primary
			}
			if primary != 0 {
				return primary
			}
		}
		return strings.Compare(a.Symbol, b.Symbol)
	})
}

// compareStockStatus ranks two rows by one sort field.
func compareStockStatus(a, b market.StockStatus, field string) int {
	switch field {
	case market.SortSymbol:
		return strings.Compare(a.Symbol, b.Symbol)
	case market.SortAttempt:
		return cmp.Compare(a.Attempt, b.Attempt)
	case market.SortSuccess:
		return cmp.Compare(a.Success, b.Success)
	case market.SortLatest:
		return cmp.Compare(a.Latest, b.Latest)
	case market.SortFailures:
		return cmp.Compare(a.Failures, b.Failures)
	default:
		return cmp.Compare(statusSeverity[a.Status], statusSeverity[b.Status])
	}
}

func (h schedule) freshness(now time.Time, row market.StockStatus, delay, stale int) string {
	if !h.sessionActive(now) {
		return "closed"
	}
	for _, interval := range h.sessions {
		start := h.at(now, interval.open)
		if now.Before(start) || now.Truncate(time.Minute).After(h.at(now, interval.close)) {
			continue
		}
		if row.Failures >= 3 {
			return "failed"
		}
		age := (now.UnixMilli() - max(row.Latest, start.UnixMilli())) / minuteMS
		switch {
		case age > int64(stale):
			return "stale"
		case age > int64(delay):
			return "delayed"
		case row.Latest < start.UnixMilli():
			return "pending"
		default:
			return "normal"
		}
	}
	return "closed"
}
