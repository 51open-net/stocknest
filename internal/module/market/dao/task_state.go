package dao

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/pkg/db"
)

type taskStateDAO struct {
	*db.BaseDAO[model.TaskState, model.TaskStateFilter]
}

func NewTaskStateDao(conn *gorm.DB) market.TaskStateDAO {
	return &taskStateDAO{db.NewBaseDAO[model.TaskState, model.TaskStateFilter](conn)}
}

func (d *taskStateDAO) Save(ctx context.Context, state *model.TaskState, opts ...db.Option) error {
	if state.ID != 0 {
		return d.BaseDAO.Save(ctx, state, opts...)
	}
	// A retry may not have received the ID from the first heartbeat.
	return d.Create(ctx, state, append(opts, db.WithClauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "instance"}},
		UpdateAll: true,
	}))...)
}
