package dao

import (
	"context"

	"github.com/samber/lo"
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

func (d *quoteDAO) Latest(ctx context.Context, userID int64) ([]model.Quote, error) {
	rows, err := d.Find(ctx, nil,
		db.WithTable("market_watches AS w"), db.WithField("q.*"),
		db.WithJoin(`JOIN market_quotes AS q ON q.symbol = w.symbol AND q.open_time = (
			SELECT MAX(h.open_time) FROM market_quotes AS h WHERE h.symbol = w.symbol
		)`),
		db.WithWhere("w.user_id = ?", userID), db.WithOrder("-w.created_at,w.symbol", nil))
	return lo.FromSlicePtr(rows), err
}
