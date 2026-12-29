package dao

import (
	"context"
	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/pkg/db"
	"gorm.io/gorm"
	"slices"
	"time"
)

type taskItemDAO struct {
	*db.BaseDAO[model.TaskItem, model.TaskItemFilter]
	conn *gorm.DB
}

func NewTaskItemDao(conn *gorm.DB) market.TaskItemDAO {
	return &taskItemDAO{db.NewBaseDAO[model.TaskItem, model.TaskItemFilter](conn), conn}
}

// Restrict the aggregation to scheduled pulls for the authorized symbols.
// A manual backfill changes the actual latest minute but never resets failures.
func (d *taskItemDAO) StockStats(ctx context.Context, symbols []string) ([]market.StockStatus, error) {
	var result []market.StockStatus
	for batch := range slices.Chunk(symbols, 500) {
		var rows []struct {
			market.StockStatus
			OpenTime, LastAttempt, LastSuccess time.Time `gorm:"type:datetime(3);serializer:task_utc"`
		}
		if err := d.conn.WithContext(ctx).Raw(`SELECT w.symbol,s.exchange_id,
 COALESCE(s.name,
 (SELECT name FROM market_quotes WHERE symbol=w.symbol ORDER BY open_time DESC LIMIT 1),'') AS name,
 (SELECT MAX(open_time) FROM market_kline_minute WHERE stock_id=s.id) AS open_time,
 a.attempt AS last_attempt, a.success AS last_success,
 (SELECT COUNT(*) FROM market_task_items f WHERE f.symbol=w.symbol AND f.task='minutes'
 AND (a.reset_at IS NULL OR f.attempt > a.reset_at) AND f.status='failed') AS failures
 FROM (SELECT symbol FROM market_watches WHERE symbol IN (?) UNION SELECT symbol FROM market_stocks WHERE symbol IN (?)) w
 LEFT JOIN market_stocks s ON s.symbol=w.symbol
 LEFT JOIN (SELECT symbol, MAX(attempt) AS attempt,
 MAX(CASE WHEN status IN ('success','fallback_success') THEN attempt END) AS success,
 MAX(CASE WHEN status <> 'failed' THEN attempt END) AS reset_at
 FROM market_task_items WHERE task='minutes' AND symbol IN (?) GROUP BY symbol) a ON a.symbol=w.symbol`, batch, batch, batch).Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			row.Latest = model.TaskMillis(row.OpenTime)
			row.Attempt = model.TaskMillis(row.LastAttempt)
			row.Success = model.TaskMillis(row.LastSuccess)
			result = append(result, row.StockStatus)
		}
	}
	return result, nil
}
