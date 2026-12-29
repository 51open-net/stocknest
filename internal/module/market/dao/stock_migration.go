package dao

import (
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/51open-net/stocknest/internal/module/market/model"
)

type stockTableMigration struct {
	name, key string
	row       any
}

// Upgrade the original symbol-keyed schema offline. MySQL DDL commits implicitly,
// so build replacement tables first and swap all names in one statement.
func upgradeStockIDs(conn *gorm.DB) error {
	tables := []stockTableMigration{
		{"market_exchanges", "id", &model.Exchange{}},
		{"market_stocks", "exchange_id", &model.Stock{}},
		{"market_kline_minute", "stock_id", &model.MinuteKLine{}},
		{"market_kline_hour", "stock_id", &model.HourKLine{}},
		{"market_kline_day", "stock_id", &model.DayKLine{}},
	}
	m := conn.Migrator()
	old := map[string]bool{}
	for _, table := range tables {
		if m.HasTable(table.name) && !m.HasColumn(table.name, table.key) {
			old[table.name] = true
		}
	}
	if len(old) == 0 {
		return nil
	}
	migrate := func(db *gorm.DB) error {
		mysql := db.Dialector.Name() == "mysql"
		source, target := map[string]string{}, map[string]string{}
		var swaps []string
		for _, t := range tables {
			source[t.name], target[t.name] = t.name, t.name
			if !old[t.name] && db.Migrator().HasTable(t.name) {
				continue
			}
			backup := t.name + "_before_stock_ids"
			if old[t.name] && db.Migrator().HasTable(backup) {
				return fmt.Errorf("backup %s already exists", backup)
			}
			if mysql {
				stage := t.name + "_next"
				target[t.name] = stage
				if !old[t.name] {
					source[t.name] = stage
				}
				tx := db.Session(&gorm.Session{})
				tx.DisableForeignKeyConstraintWhenMigrating = true
				if err := tx.Table(stage).Migrator().CreateTable(t.row); err != nil {
					return err
				}
				if strings.HasPrefix(t.name, "market_kline_") {
					if err := ensureKLineIndex(db, stage, "uk_stock_id_open_time"); err != nil {
						return err
					}
				}
				if old[t.name] {
					swaps = append(swaps, t.name+" TO "+backup)
				}
				swaps = append(swaps, stage+" TO "+t.name)
			} else {
				if old[t.name] {
					if err := db.Migrator().RenameTable(t.name, backup); err != nil {
						return err
					}
					source[t.name] = backup
				}
				if err := db.Migrator().CreateTable(t.row); err != nil {
					return err
				}
			}
		}
		if err := copyStocks(db, source, target, old, tables); err != nil {
			return fmt.Errorf("migrate stocks and exchanges: %w", err)
		}
		for _, t := range tables[2:] {
			if !old[t.name] {
				continue
			}
			if err := copyKLines(db, source[t.name], target[t.name], target["market_stocks"]); err != nil {
				return fmt.Errorf("copy %s: %w", t.name, err)
			}
		}

		if mysql {
			return db.Exec("RENAME TABLE " + strings.Join(swaps, ", ")).Error
		}
		return nil
	}
	if conn.Dialector.Name() == "mysql" {
		return migrate(conn)
	}
	return conn.Transaction(migrate)
}
func copyStocks(db *gorm.DB, source, target map[string]string, old map[string]bool, tables []stockTableMigration) error {
	exchangeTable, stockTable := target["market_exchanges"], target["market_stocks"]
	if old["market_exchanges"] {
		fields := "code,name,time_zone,sessions"
		if err := db.Exec("INSERT INTO " + exchangeTable + " (" + fields + ") SELECT " + fields + " FROM " + source["market_exchanges"] + " ORDER BY code").Error; err != nil {
			return err
		}
	}
	if err := seedExchanges(db.Table(exchangeTable)); err != nil {
		return err
	}
	var exchanges []model.Exchange
	if err := db.Table(exchangeTable).Find(&exchanges).Error; err != nil {
		return err
	}
	ids := map[string]int64{}
	for _, e := range exchanges {
		ids[e.Code] = e.ID
	}
	var stocks []model.Stock
	if old["market_stocks"] {
		if err := db.Table(source["market_stocks"]).Select("symbol,name,currency,created_at").Find(&stocks).Error; err != nil {
			return err
		}
	}
	queries := []string{"SELECT symbol FROM market_watches"}
	for _, t := range tables[2:] {
		if old[t.name] {
			queries = append(queries, "SELECT symbol FROM "+source[t.name])
		}
	}
	var missing []string
	if err := db.Raw("SELECT DISTINCT symbol FROM (" + strings.Join(queries, " UNION ") + ") symbols WHERE symbol NOT IN (SELECT symbol FROM " + source["market_stocks"] + ")").Scan(&missing).Error; err != nil {
		return err
	}
	for _, symbol := range missing {
		var quotes []model.Quote
		if err := db.Select("name,currency").Where("symbol = ?", symbol).Order("open_time DESC").Limit(1).Find(&quotes).Error; err != nil {
			return err
		}
		code, _, _ := strings.Cut(symbol, ".")
		stock := model.Stock{Symbol: symbol, Name: symbol, Currency: map[string]string{"SH": "CNY", "SZ": "CNY", "HK": "HKD", "US": "USD"}[code], CreatedAt: time.Now()}
		if len(quotes) > 0 {
			stock.Name, stock.Currency = quotes[0].Name, quotes[0].Currency
		}
		stocks = append(stocks, stock)
	}
	for i := range stocks {
		code, _, _ := strings.Cut(stocks[i].Symbol, ".")
		stocks[i].ExchangeID = ids[code]
		if ids[code] == 0 || stocks[i].Currency == "" {
			return fmt.Errorf("cannot resolve stock %q", stocks[i].Symbol)
		}
	}
	if len(stocks) > 0 {
		if err := db.Table(stockTable).CreateInBatches(stocks, 500).Error; err != nil {
			return err
		}
	}

	return nil
}

func copyKLines(db *gorm.DB, from, to, stockTable string) error {
	result := db.Exec("INSERT INTO " + to + " (id,stock_id,open_time,open,high,low,source,close,volume) " +
		"SELECT k.id,s.id,k.open_time,k.open,k.high,k.low,k.source,k.close,k.volume FROM " + from + " k JOIN " + stockTable + " s ON s.symbol=k.symbol")
	if result.Error != nil {
		return result.Error
	}
	var total int64
	if err := db.Table(from).Count(&total).Error; err != nil {
		return err
	}
	if result.RowsAffected != total {
		return fmt.Errorf("copied %d of %d rows from %s", result.RowsAffected, total, from)
	}

	return nil
}
