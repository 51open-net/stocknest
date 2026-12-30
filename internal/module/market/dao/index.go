package dao

import (
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var klinePeriods = []string{"minute", "hour", "day"}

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
