package dao

import (
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/51open-net/stocknest/pkg/db"
)

var klinePeriods = []string{"minute", "hour", "day"}

// RenameIndexes upgrades existing market index names without changing table layouts.
func RenameIndexes(conn *gorm.DB) error {
	if err := renameCommonIndexes(conn); err != nil {
		return err
	}
	return renameStockIndexes(conn)
}

func renameCommonIndexes(conn *gorm.DB) error {
	for _, idx := range []struct{ table, old, name string }{
		{"market_quotes", "idx_market_quotes_symbol_open_time", "uk_symbol_open_time"},
		{"market_task_items", "idx_market_task_items_attempt", "idx_attempt"},
		{"market_task_runs", "idx_market_task_runs_instance", "idx_instance"},
		{"market_task_runs", "idx_market_task_runs_started", "idx_started"},
		{"market_task_runs", "idx_market_task_runs_status", "idx_run_status"},
		{"market_task_states", "idx_market_task_states_heartbeat", "idx_heartbeat"},
	} {
		if err := db.RenameIndex(conn, idx.table, idx.old, idx.name); err != nil {
			return err
		}
	}
	return nil
}

func renameStockIndexes(conn *gorm.DB) error {
	for _, idx := range []struct{ table, old, name string }{
		{"market_exchanges", "idx_market_exchanges_code", "uk_code"},
		{"market_stocks", "idx_market_stocks_exchange_id", "idx_exchange_id"},
		{"market_stocks", "idx_market_stocks_symbol", "uk_symbol"},
	} {
		if err := db.RenameIndex(conn, idx.table, idx.old, idx.name); err != nil {
			return err
		}
	}
	for _, period := range klinePeriods {
		table := "market_kline_" + period
		if err := db.RenameIndex(conn, table, "idx_"+table+"_stock_open_time", klineIndexName(conn, period)); err != nil {
			return err
		}
	}
	return nil
}

func klineIndexName(conn *gorm.DB, period string) string {
	const name = "uk_stock_id_open_time"
	// SQLite index names are database-wide, MySQL scopes them to a table.
	if conn.Dialector.Name() == "sqlite" {
		return name + "_" + period
	}
	return name
}

func ensureKLineIndex(conn *gorm.DB, table, name string) error {
	if conn.Migrator().HasIndex(table, name) {
		return nil
	}
	if err := conn.Exec("CREATE UNIQUE INDEX ? ON ? (stock_id, open_time)", clause.Column{Name: name}, clause.Table{Name: table}).Error; err != nil {
		return fmt.Errorf("create index %s.%s: %w", table, name, err)
	}
	return nil
}
