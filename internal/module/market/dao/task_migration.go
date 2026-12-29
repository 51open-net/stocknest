package dao

import (
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/schema"

	"github.com/51open-net/stocknest/internal/module/market/model"
)

// Convert integer milliseconds before AutoMigrate can cast them as calendar dates.
func upgradeTaskTables(conn *gorm.DB) error {
	for _, row := range []schema.Tabler{&model.TaskRun{}, &model.TaskItem{}, &model.TaskState{}} {
		if !conn.Migrator().HasTable(row) {
			continue
		}
		if err := upgradeTaskTable(conn, row); err != nil {
			return fmt.Errorf("%s: %w", row.TableName(), err)
		}
	}
	return nil
}

func upgradeTaskTable(conn *gorm.DB, row schema.Tabler) error {
	columns, err := conn.Migrator().ColumnTypes(row)
	if err != nil {
		return err
	}
	mysql := conn.Dialector.Name() == "mysql"
	var fields, values []string
	convert := false
	for _, col := range columns {
		name := conn.Statement.Quote(col.Name())
		value := name
		switch col.Name() {
		case "scheduled", "started", "finished", "attempt", "first", "last", "boot", "heartbeat", "last_error":
			if strings.Contains(strings.ToLower(col.DatabaseTypeName()), "int") {
				convert = true
				// Arithmetic from a UTC epoch avoids the MySQL session time zone.
				if mysql {
					value = "TIMESTAMPADD(MICROSECOND, NULLIF(" + name + ", 0) * 1000, '1970-01-01 00:00:00.000')"
				} else {
					value = "strftime('%Y-%m-%d %H:%M:%f', NULLIF(" + name + ", 0) / 1000.0, 'unixepoch')"
				}
			}
		}
		fields = append(fields, name)
		values = append(values, value)
	}
	if !convert && slices.Contains(fields, conn.Statement.Quote("id")) {
		return nil
	}
	table := row.TableName()
	copyRows := func(tx *gorm.DB, dst, src string) error {
		return tx.Exec("INSERT INTO " + dst + " (" + strings.Join(fields, ",") + ") SELECT " + strings.Join(values, ",") + " FROM " + src).Error
	}
	old := table + "_before_datetime"
	if mysql {
		// MySQL commits DDL implicitly. Swap names only after the full copy succeeds.
		next := table + "_next"
		if conn.Migrator().HasTable(old) || conn.Migrator().HasTable(next) {
			return fmt.Errorf("migration table %s or %s already exists", old, next)
		}
		if err := conn.Table(next).Migrator().CreateTable(row); err != nil {
			return err
		}
		if err := copyRows(conn, next, table); err != nil {
			return err
		}
		return conn.Exec("RENAME TABLE " + table + " TO " + old + ", " + next + " TO " + table).Error
	}
	// SQLite index names are global. Release them before recreating the table.
	return conn.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("CREATE TABLE " + old + " AS SELECT * FROM " + table).Error; err != nil {
			return err
		}
		if err := tx.Migrator().DropTable(row); err != nil {
			return err
		}
		if err := tx.Migrator().CreateTable(row); err != nil {
			return err
		}
		if err := copyRows(tx, table, old); err != nil {
			return err
		}
		return tx.Migrator().DropTable(old)
	})
}
