package dao

import (
	"context"
	"fmt"
	"time"

	"github.com/samber/lo"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/pkg/db"
)

type minuteKLineDAO struct {
	*db.BaseDAO[model.MinuteKLine, model.KLineFilter]
	conn       *gorm.DB
	aggregator market.KLineAggregator
}

func NewMinuteKLineDao(conn *gorm.DB, aggregator market.KLineAggregator) market.MinuteKLineDAO {
	return &minuteKLineDAO{BaseDAO: db.NewBaseDAO[model.MinuteKLine, model.KLineFilter](conn), conn: conn, aggregator: aggregator}
}

func (d *minuteKLineDAO) SaveMinutes(ctx context.Context, rows []model.MinuteKLine) error {
	if len(rows) == 0 {
		return nil
	}
	return d.Transaction(ctx, func(tx *gorm.DB) error {
		if err := saveMinutes(ctx, tx, rows); err != nil {
			return err
		}
		return d.aggregator.Update(klineTx{tx, true}, rows)
	})
}

type klineTx struct {
	tx    *gorm.DB
	write bool
}

func (t klineTx) StockExchange(stockID int64) (*model.Exchange, error) {
	return NewExchangeDao(t.tx).FindOne(t.tx.Statement.Context, nil,
		db.WithField("market_exchanges.*"),
		db.WithJoin("JOIN market_stocks s ON s.exchange_id = market_exchanges.id"),
		db.WithWhere("s.id = ?", stockID))
}

func (d *minuteKLineDAO) WithKLines(ctx context.Context, write bool, fn func(market.KLineTx) error) error {
	return d.Transaction(ctx, func(tx *gorm.DB) error { return fn(klineTx{tx, write}) })
}

func (d *minuteKLineDAO) MinuteStocks(ctx context.Context) ([]*model.Stock, error) {
	return NewStockDao(d.conn).Find(ctx, nil, db.WithWhere("id IN (SELECT stock_id FROM market_kline_minute)"))
}

// SUBSTR operates on UTC DATETIME text in both MySQL and SQLite.
func (d *minuteKLineDAO) MinuteHours(ctx context.Context, stockID int64, since time.Time) ([]time.Time, error) {
	q := d.conn.WithContext(ctx).Model(&model.MinuteKLine{}).Where("stock_id = ?", stockID)
	if !since.IsZero() {
		q = q.Where("open_time >= ?", since.UTC().Format(time.DateTime))
	}
	var keys []string
	if err := q.Select("DISTINCT SUBSTR(open_time, 1, 13) AS hour_key").Order("hour_key").Scan(&keys).Error; err != nil {
		return nil, err
	}
	hours := make([]time.Time, len(keys))
	for i, key := range keys {
		at, err := time.Parse("2006-01-02 15", key)
		if err != nil {
			return nil, fmt.Errorf("parse minute hour: %w", err)
		}
		hours[i] = at
	}
	return hours, nil
}

func findKLines[T schema.Tabler](t klineTx, stockID int64, start, end time.Time, opts ...db.Option) ([]*T, error) {
	filter := &model.KLineFilter{
		StockID:  db.Eq(stockID),
		OpenTime: db.Gte(start.UTC().Format(time.DateTime)),
	}
	opts = append(opts, db.WithWhere("open_time < ?", end.UTC().Format(time.DateTime)), db.WithOrder("open_time", nil))
	if t.write {
		opts = append(opts, db.WithClauses(clause.Locking{Strength: "UPDATE"}))
	}
	return db.NewBaseDAO[T, model.KLineFilter](t.tx).Find(t.tx.Statement.Context, filter, opts...)
}

func (t klineTx) Minutes(stockID int64, start, end time.Time) ([]model.MinuteKLine, error) {
	rows, err := findKLines[model.MinuteKLine](t, stockID, start, end)
	return lo.FromSlicePtr(rows), err
}

func (t klineTx) Hours(day market.TradingDay) ([]model.HourKLine, error) {
	rows, err := findKLines[model.HourKLine](t, day.StockID, day.Start, day.End)
	return lo.FromSlicePtr(rows), err
}

func (t klineTx) Day(day market.TradingDay) (*model.DayKLine, error) {
	rows, err := findKLines[model.DayKLine](t, day.StockID, day.Start, day.End, db.WithPaging(1, 1))
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return rows[0], nil
}

func aggregateUpsert() db.Option {
	return db.WithClauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "stock_id"}, {Name: "open_time"}},
		DoUpdates: clause.AssignmentColumns([]string{"open", "high", "low", "close", "volume", "source"}),
	})
}

func (t klineTx) SaveHours(rows []model.HourKLine) error {
	return NewHourKLineDao(t.tx).CreateInBatches(t.tx.Statement.Context, rows, 100, aggregateUpsert())
}

func (t klineTx) SaveDay(row *model.DayKLine) error {
	return NewDayKLineDao(t.tx).Create(t.tx.Statement.Context, row, aggregateUpsert())
}

func saveMinutes(ctx context.Context, tx *gorm.DB, rows []model.MinuteKLine) error {
	updates := clause.AssignmentColumns([]string{"open", "high", "low", "close", "volume", "source"})
	if rows[0].Source == "tencent" {
		// Preserve complete OHLC data when only closing prices are available.
		updates = clause.AssignmentColumns([]string{"close", "volume"})
		for i, assignment := range updates {
			incoming := assignment.Value
			if tx.Dialector.Name() == "mysql" {
				incoming = gorm.Expr("VALUES(?)", assignment.Column)
			}
			updates[i].Value = gorm.Expr("CASE WHEN source = 'tencent' THEN ? ELSE ? END", incoming, assignment.Column)
		}
	}
	return db.NewBaseDAO[model.MinuteKLine, model.KLineFilter](tx).CreateInBatches(ctx, rows, 100, omitID, db.WithClauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "stock_id"}, {Name: "open_time"}},
		DoUpdates: updates,
	}))
}
