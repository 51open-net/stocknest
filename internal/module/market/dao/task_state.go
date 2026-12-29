package dao

import (
	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/pkg/db"
	"gorm.io/gorm"
)

type taskStateDAO struct {
	*db.BaseDAO[model.TaskState, model.TaskStateFilter]
}

func NewTaskStateDao(conn *gorm.DB) market.TaskStateDAO {
	return &taskStateDAO{db.NewBaseDAO[model.TaskState, model.TaskStateFilter](conn)}
}
