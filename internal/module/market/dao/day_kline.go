package dao

import (
	"gorm.io/gorm"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/pkg/db"
)

type dayKLineDAO struct {
	*db.BaseDAO[model.DayKLine, model.KLineFilter]
}

func NewDayKLineDao(conn *gorm.DB) market.DayKLineDAO {
	return &dayKLineDAO{BaseDAO: db.NewBaseDAO[model.DayKLine, model.KLineFilter](conn)}
}
