package dao

import (
	"gorm.io/gorm"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/pkg/db"
)

type stockDAO struct {
	*db.BaseDAO[model.Stock, model.StockFilter]
}

func NewStockDao(conn *gorm.DB) market.StockDAO {
	return &stockDAO{BaseDAO: db.NewBaseDAO[model.Stock, model.StockFilter](conn)}
}
