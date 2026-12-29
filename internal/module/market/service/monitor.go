package service

import (
	"context"
	"slices"
	"time"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/pkg/db"
)

func (s *Service) ListTaskRuns(ctx context.Context, q market.RunQuery) ([]*model.TaskRun, error) {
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

func (s *Service) StockStatus(ctx context.Context, userID int64, admin bool) ([]market.StockStatus, error) {
	var watches []string
	var err error
	if admin {
		watches, err = s.watches.AllSymbols(ctx)
	} else {
		watches, err = s.watches.Symbols(ctx, userID)
	}
	if err != nil {
		return nil, err
	}
	symbols := slices.Clone(watches)
	if admin {
		stocks, err := s.ListStocks(ctx)
		if err != nil {
			return nil, err
		}
		for _, stock := range stocks {
			if !slices.Contains(watches, stock.Symbol) {
				symbols = append(symbols, stock.Symbol)
			}
		}
	}
	hours, err := s.schedules(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.items.StockStats(ctx, symbols)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	for i := range rows {
		row := &rows[i]
		h, ok := hours[row.ExchangeID]
		switch {
		case !slices.Contains(watches, row.Symbol):
			row.Status = "unwatched"
		case !ok:
			row.Status = "unknown"
		default:
			row.Status = h.freshness(now, *row, s.delay, s.stale)
		}
	}
	return rows, nil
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
