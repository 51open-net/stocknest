package dao

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/pkg/db"
)

type taskRunDAO struct {
	*db.BaseDAO[model.TaskRun, model.TaskRunFilter]
}

func NewTaskRunDao(conn *gorm.DB) market.TaskRunDAO {
	return &taskRunDAO{db.NewBaseDAO[model.TaskRun, model.TaskRunFilter](conn)}
}

func (d *taskRunDAO) Finish(ctx context.Context, r *model.TaskRun, items []model.TaskItem) error {
	return d.Transaction(ctx, func(tx *gorm.DB) error {
		if err := NewTaskItemDao(tx).CreateInBatches(ctx, items, 200); err != nil {
			return err
		}
		return NewTaskRunDao(tx).Save(ctx, r)
	})
}

func (d *taskRunDAO) List(ctx context.Context, q market.RunQuery) ([]*model.TaskRun, int64, error) {
	f := &model.TaskRunFilter{
		Task:   db.Eq(q.Task, db.OmitIfZero[string]()),
		Status: db.Eq(q.Status, db.OmitIfZero[string]()),
	}
	var opts []db.Option
	if q.Start > 0 {
		f.Started = db.Gte(model.TaskDateTime(time.UnixMilli(q.Start)))
	}
	if q.End > 0 {
		opts = append(opts, db.WithWhere("started < ?", model.TaskDateTime(time.UnixMilli(q.End))))
	}
	if q.Symbol != "" {
		opts = append(opts, db.WithWhere("EXISTS (SELECT 1 FROM market_task_items i WHERE i.run_id = market_task_runs.id AND i.symbol = ?)", q.Symbol))
	}
	total, err := d.Count(ctx, f, opts...)
	if err != nil || total == 0 {
		return nil, 0, err
	}
	opts = append(opts, db.WithOrder("-started,-id", nil), db.WithPaging(q.Page, q.PageSize))
	runs, err := d.Find(ctx, f, opts...)
	return runs, total, err
}

// Bound each delete and avoid dialect-specific DELETE LIMIT syntax.
func (d *taskRunDAO) Maintain(ctx context.Context, now int64) error {
	return d.Transaction(ctx, func(tx *gorm.DB) error {
		at := time.UnixMilli(now)
		stale := model.TaskDateTime(at.Add(-2 * time.Minute))
		live := tx.Model(&model.TaskState{}).Select("instance").Where("heartbeat >= ? AND stopped = ?", stale, false)
		if err := tx.Model(&model.TaskRun{}).Where("status = ? AND started < ? AND instance NOT IN (?)", "running", stale, live).Updates(map[string]any{"status": "interrupted", "finished": model.TaskDateTime(at)}).Error; err != nil {
			return err
		}
		const day = 24 * time.Hour
		for _, p := range []struct {
			row    any
			column string
			days   time.Duration
		}{{&model.TaskItem{}, "attempt", 14}, {&model.TaskRun{}, "started", 90}} {
			var ids []int64
			if err := tx.Model(p.row).Where(p.column+" < ?", model.TaskDateTime(at.Add(-p.days*day))).Limit(2000).Pluck("id", &ids).Error; err != nil {
				return err
			}
			if len(ids) > 0 {
				if err := tx.Delete(p.row, ids).Error; err != nil {
					return err
				}
			}
		}
		_, err := NewTaskStateDao(tx).Delete(ctx, &model.TaskStateFilter{
			Heartbeat: db.Lt(model.TaskDateTime(at.Add(-90 * day))),
		})
		return err
	})
}
