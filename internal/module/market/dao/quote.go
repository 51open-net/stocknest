package dao

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/pkg/db"
)

type quoteDAO struct {
	*db.BaseDAO[model.Quote, model.QuoteFilter]
}

func NewQuoteDao(conn *gorm.DB) market.QuoteDAO {
	return &quoteDAO{BaseDAO: db.NewBaseDAO[model.Quote, model.QuoteFilter](conn)}
}

func (d *quoteDAO) SaveQuotes(ctx context.Context, quotes []model.Quote) error {
	return d.CreateInBatches(ctx, quotes, 100, omitID, db.WithClauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "symbol"}, {Name: "open_time"}},
		DoNothing: true,
	}))
}

func omitID(tx *gorm.DB) *gorm.DB { return tx.Omit("ID") }
