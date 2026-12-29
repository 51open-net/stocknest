package dao

import (
	"gorm.io/gorm"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/pkg/db"
)

type exchangeDAO struct {
	*db.BaseDAO[model.Exchange, model.ExchangeFilter]
}

func NewExchangeDao(conn *gorm.DB) market.ExchangeDAO {
	return &exchangeDAO{db.NewBaseDAO[model.Exchange, model.ExchangeFilter](conn)}
}
