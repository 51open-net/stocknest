package service

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/51open-net/stocknest/internal/logging"
	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/pkg/db"
)

// ListTaskRuns returns the execution records that match the request.
func (s *Service) ListTaskRuns(ctx context.Context, req *model.ListTaskRunsRequest) ([]*model.TaskRun, int, error) {
	filter := &model.TaskRunFilter{
		Task:   db.Eq(req.Task, db.OmitIfZero[string]()),
		Status: db.Eq(req.Status, db.OmitIfZero[string]()),
	}
	var opts []db.Option
	if req.Start > 0 {
		filter.Started = db.Gte(model.TaskDateTime(time.UnixMilli(req.Start)))
	}
	if req.End > 0 {
		opts = append(opts, db.WithWhere("started < ?", model.TaskDateTime(time.UnixMilli(req.End))))
	}
	if req.Symbol != "" {
		opts = append(opts, db.WithWhere("EXISTS (SELECT 1 FROM market_task_items i WHERE i.run_id = market_task_runs.id AND i.symbol = ?)", req.Symbol))
	}
	total := 0
	if req.Count {
		count, err := s.runs.Count(ctx, filter, opts...)
		if err != nil {
			return nil, 0, logging.Error(ctx, s.log(ctx), "count task runs failed", err)
		}
		total = int(count)
	}
	opts = append(opts, db.WithOrder("-started,-id", nil))
	opts = append(opts, listPaging(req.Page, req.PageSize)...)
	runs, err := s.runs.Find(ctx, filter, opts...)
	if err != nil {
		return nil, 0, logging.Error(ctx, s.log(ctx), "list task runs failed", err, "task", req.Task, "status", req.Status)
	}
	return runs, total, nil
}
func (s *Service) GetTaskRun(ctx context.Context, id int64) (*model.TaskRun, []*model.TaskItem, error) {
	row, err := s.runs.FindOneByID(ctx, id)
	if err != nil {
		return nil, nil, logging.Error(ctx, s.log(ctx), "read task run failed", err, "run_id", id)
	}
	items, err := s.items.Find(ctx, &model.TaskItemFilter{RunID: db.Eq(id)}, db.WithOrder("id", nil))
	if err != nil {
		return nil, nil, logging.Error(ctx, s.log(ctx), "list task run items failed", err, "run_id", id)
	}
	return row, items, nil
}

func (s *Service) CollectionOverview(ctx context.Context) (market.Overview, error) {
	now := time.Now()
	since := model.TaskDateTime(now.Add(-24 * time.Hour))
	states, err := s.states.Find(ctx, &model.TaskStateFilter{Heartbeat: db.Gte(since)}, db.WithOrder("-heartbeat", nil))
	if err != nil {
		return market.Overview{}, logging.Error(ctx, s.log(ctx), "list task states failed", err)
	}
	runs, err := s.runs.Find(ctx, &model.TaskRunFilter{Started: db.Gte(since)}, db.WithWhere("trigger_type <> ?", "manual"), db.WithOrder("scheduled", nil))
	if err != nil {
		return market.Overview{}, logging.Error(ctx, s.log(ctx), "list collection runs failed", err)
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
// selected by the request. The default order lists healthy stocks first.
func (s *Service) StockStatus(ctx context.Context, req *model.ListStockCollectionStatusRequest) ([]market.StockStatus, int, error) {
	sort, err := market.ParseSort(req.SortBy, market.StatusSortFields...)
	if err != nil {
		return nil, 0, err
	}
	hours, err := s.schedules(ctx)
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.items.StockStats(ctx)
	if err != nil {
		return nil, 0, logging.Error(ctx, s.log(ctx), "read collection statistics failed", err)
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
	total := len(rows)
	return pageRows(rows, req.Page, req.PageSize), total, nil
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

// statusComparators ranks two rows for each sortable collection status field.
var statusComparators = map[string]func(a, b market.StockStatus) int{
	"symbol":   func(a, b market.StockStatus) int { return strings.Compare(a.Symbol, b.Symbol) },
	"attempt":  func(a, b market.StockStatus) int { return cmp.Compare(a.Attempt, b.Attempt) },
	"success":  func(a, b market.StockStatus) int { return cmp.Compare(a.Success, b.Success) },
	"latest":   func(a, b market.StockStatus) int { return cmp.Compare(a.Latest, b.Latest) },
	"failures": func(a, b market.StockStatus) int { return cmp.Compare(a.Failures, b.Failures) },
	"status": func(a, b market.StockStatus) int {
		return cmp.Compare(statusSeverity[a.Status], statusSeverity[b.Status])
	},
}

// compareStockStatus ranks two rows by one sort field.
func compareStockStatus(a, b market.StockStatus, field string) int {
	compare, ok := statusComparators[field]
	if !ok {
		compare = statusComparators["status"]
	}
	return compare(a, b)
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
