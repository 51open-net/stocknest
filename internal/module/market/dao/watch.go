package dao

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/pkg/db"
)

type watchDAO struct {
	*db.BaseDAO[model.Watch, model.WatchFilter]
}

func NewWatchDao(conn *gorm.DB) market.WatchDAO {
	return &watchDAO{BaseDAO: db.NewBaseDAO[model.Watch, model.WatchFilter](conn)}
}

// Follow commits the stock, watch and first quote together.
func (d *watchDAO) Follow(ctx context.Context, userID int64, stock *model.Stock, q model.Quote) error {
	return d.Transaction(ctx, func(tx *gorm.DB) error {
		ignoreDuplicate := db.WithClauses(clause.OnConflict{DoNothing: true})
		if err := NewStockDao(tx).Create(ctx, stock, ignoreDuplicate); err != nil {
			return err
		}
		watch := model.Watch{UserID: userID, Symbol: q.Symbol}
		if err := NewWatchDao(tx).Create(ctx, &watch, ignoreDuplicate); err != nil {
			return err
		}
		return NewQuoteDao(tx).SaveQuotes(ctx, []model.Quote{q})
	})
}
