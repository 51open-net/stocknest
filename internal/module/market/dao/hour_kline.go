package dao

import (
	"gorm.io/gorm"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/pkg/db"
)

type hourKLineDAO struct {
	*db.BaseDAO[model.HourKLine, model.KLineFilter]
}

func NewHourKLineDao(conn *gorm.DB) market.HourKLineDAO {
	return &hourKLineDAO{BaseDAO: db.NewBaseDAO[model.HourKLine, model.KLineFilter](conn)}
}
