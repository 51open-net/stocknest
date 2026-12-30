package dao

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/pkg/db"
)

type stockDAO struct {
	*db.BaseDAO[model.Stock, model.StockFilter]
	conn *gorm.DB
}

func NewStockDao(conn *gorm.DB) market.StockDAO {
	return &stockDAO{BaseDAO: db.NewBaseDAO[model.Stock, model.StockFilter](conn), conn: conn}
}

// Delete removes the stock and all data owned by its catalog entry atomically.
func (d *stockDAO) Delete(ctx context.Context, filter *model.StockFilter) (int64, error) {
	stock, err := d.FindOne(ctx, filter)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var deleted int64
	err = d.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, table := range []string{"market_kline_minute", "market_kline_hour", "market_kline_day"} {
			if err := tx.Exec("DELETE FROM "+table+" WHERE stock_id = ?", stock.ID).Error; err != nil {
				return err
			}
		}
		for _, table := range []string{"market_quotes", "market_task_items"} {
			if err := tx.Exec("DELETE FROM "+table+" WHERE symbol = ?", stock.Symbol).Error; err != nil {
				return err
			}
		}
		result := tx.Delete(&model.Stock{}, stock.ID)
		deleted = result.RowsAffected
		return result.Error
	})
	return deleted, err
}
