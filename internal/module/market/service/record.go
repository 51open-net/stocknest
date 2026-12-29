package service

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
)

func (s *Service) monitorError(err error) {
	if err != nil {
		s.recordError.Store(time.Now().UnixMilli())
		slog.Error("collection monitoring incomplete", "instance", s.instance, "error", err)
	}
}

// Keep heartbeats independent of provider latency and of the acquisition transaction.
func (s *Service) RunMonitor(ctx context.Context, logger *slog.Logger, enabled bool) {
	state := &model.TaskState{Instance: s.instance, Enabled: enabled, Boot: time.Now().UnixMilli()}
	beat := func(stopped bool) {
		write, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		state.Heartbeat = time.Now().UnixMilli()
		state.Stopped = stopped
		state.LastError = s.recordError.Load()
		s.monitorError(s.states.Save(write, state))
	}
	beat(false)
	defer beat(true)
	logger.Info("collection monitor started", "instance", s.instance, "minute_sync", enabled)
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	var cleanup sync.WaitGroup
	defer cleanup.Wait()
	cleanup.Go(func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for ctx.Err() == nil {
			s.monitorError(s.runs.Maintain(ctx, time.Now().UnixMilli()))
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	})
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			beat(false)
		}
	}
}

type recording struct {
	*model.TaskRun
	s     *Service
	items []model.TaskItem
}

func (s *Service) begin(ctx context.Context, task, trigger string, userID int64, planned time.Time) *recording {
	r := &recording{s: s, TaskRun: &model.TaskRun{Task: task, TriggerType: trigger, Instance: s.instance, UserID: userID, Started: time.Now().UnixMilli(), Scheduled: planned.UnixMilli(), Status: "running"}}
	write, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if err := s.runs.Create(write, r.TaskRun); err != nil {
		s.monitorError(err)
		r.ID = 0
	}
	return r
}

// Store only classified errors. Provider URLs and database errors may contain sensitive data.
func reason(err error) string {
	var e net.Error
	switch {
	case err == nil:
		return ""
	case errors.Is(err, context.Canceled):
		return "已取消"
	case errors.As(err, &e) && e.Timeout():
		return "请求超时"
	default:
		return "数据源请求或解析失败"
	}
}

func (r *recording) add(start time.Time, m market.MinuteResult) {
	item := model.TaskItem{RunID: r.ID, Task: r.Task, Symbol: m.Symbol, Attempt: start.UnixMilli(), Source: m.Source, Duration: time.Since(start).Milliseconds(), Rows: m.Count, Fallback: m.FallbackReason}
	if !m.First.IsZero() {
		item.First = m.First.UnixMilli()
		item.Last = m.Last.UnixMilli()
	}
	switch {
	case errors.Is(m.Err, context.Canceled):
		item.Status = "cancelled"
	case m.Err != nil:
		item.Status = "failed"
		item.Message = reason(m.Err)
		if m.ErrorStage != "" {
			item.Message = m.ErrorStage
		}
		r.Failed++
	case m.Count == 0 && r.Task != "settlement":
		item.Status = "no_data"
		r.Empty++
	default:
		item.Status = "success"
		if item.Fallback != "" {
			item.Status = "fallback_success"
		}
		r.Succeeded++
	}
	r.Rows += item.Rows
	r.items = append(r.items, item)
}

func (r *recording) end(ctx context.Context) {
	if r.ID == 0 {
		return
	}
	r.Finished = time.Now().UnixMilli()
	switch {
	case ctx.Err() != nil:
		r.Status = "cancelled"
	case r.Message != "":
		r.Status = "failed"
	case r.Total == 0:
		r.Status = "skipped"
	case r.Failed == r.Total:
		r.Status = "failed"
	case r.Empty == r.Total:
		r.Status = "no_data"
	case r.Failed+r.Empty > 0:
		r.Status = "partial"
	default:
		r.Status = "success"
	}
	write, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if err := r.s.runs.Finish(write, r.TaskRun, r.items); err != nil {
		r.s.monitorError(err)
		if write.Err() == nil && len(r.items) > 0 {
			r.Message += " 股票明细保存失败"
			r.s.monitorError(r.s.runs.Finish(write, r.TaskRun, nil))
		}
	}
}
