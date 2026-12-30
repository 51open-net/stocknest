package dao

import (
	"context"
	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/pkg/db"
	"gorm.io/gorm"
	"time"
)

type taskItemDAO struct {
	*db.BaseDAO[model.TaskItem, model.TaskItemFilter]
	conn *gorm.DB
}

func NewTaskItemDao(conn *gorm.DB) market.TaskItemDAO {
	return &taskItemDAO{db.NewBaseDAO[model.TaskItem, model.TaskItemFilter](conn), conn}
}

// Restrict the aggregation to scheduled pulls for the stock catalog.
// A manual backfill changes the actual latest minute but never resets failures.
func (d *taskItemDAO) StockStats(ctx context.Context) ([]market.StockStatus, error) {
	var result []market.StockStatus
	var rows []struct {
		market.StockStatus
		OpenTime                 time.Time `gorm:"type:datetime(3);serializer:market_utc"`
		LastAttempt, LastSuccess time.Time `gorm:"type:datetime(3);serializer:task_local"`
	}
	if err := d.conn.WithContext(ctx).Raw(`SELECT s.symbol,s.exchange_id,s.name,s.collection_enabled,
 (SELECT MAX(open_time) FROM market_kline_minute WHERE stock_id=s.id) AS open_time,
 a.attempt AS last_attempt, a.success AS last_success,
 (SELECT COUNT(*) FROM market_task_items f WHERE f.symbol=s.symbol AND f.task='minutes'
 AND (a.reset_at IS NULL OR f.attempt > a.reset_at) AND f.status='failed') AS failures
 FROM market_stocks s
 LEFT JOIN (SELECT symbol, MAX(attempt) AS attempt,
 MAX(CASE WHEN status IN ('success','fallback_success') THEN attempt END) AS success,
 MAX(CASE WHEN status <> 'failed' THEN attempt END) AS reset_at
 FROM market_task_items WHERE task='minutes' GROUP BY symbol) a ON a.symbol=s.symbol ORDER BY s.symbol`).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		row.Latest = model.TaskMillis(row.OpenTime)
		row.Attempt = model.TaskMillis(row.LastAttempt)
		row.Success = model.TaskMillis(row.LastSuccess)
		result = append(result, row.StockStatus)
	}
	return result, nil
}
