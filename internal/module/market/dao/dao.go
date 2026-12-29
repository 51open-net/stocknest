package dao

import (
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/51open-net/stocknest/internal/module/market/model"
)

// Migrate initializes supported markets without overwriting customized hours.
func Migrate(conn *gorm.DB) error {
	if err := renameCommonIndexes(conn); err != nil {
		return err
	}
	if err := upgradeTaskTables(conn); err != nil {
		return fmt.Errorf("migrate task tables: %w", err)
	}
	if err := conn.AutoMigrate(&model.TaskRun{}, &model.TaskItem{}, &model.TaskState{}); err != nil {
		return err
	}
	if err := conn.AutoMigrate(&model.Watch{}, &model.Quote{}); err != nil {
		return err
	}
	return MigrateStockIDs(conn)
}

// MigrateStockIDs upgrades the stock catalog and its dependent market tables.
func MigrateStockIDs(conn *gorm.DB) error {
	if err := upgradeStockIDs(conn); err != nil {
		return err
	}
	if err := renameStockIndexes(conn); err != nil {
		return err
	}
	if err := conn.AutoMigrate(&model.Exchange{}, &model.Stock{}, &model.MinuteKLine{}, &model.HourKLine{}, &model.DayKLine{}); err != nil {
		return err
	}
	for _, period := range klinePeriods {
		if err := ensureKLineIndex(conn, "market_kline_"+period, klineIndexName(conn, period)); err != nil {
			return err
		}
	}
	return seedExchanges(conn)
}

func seedExchanges(conn *gorm.DB) error {
	mainland := []model.TradingSession{{Open: "09:30", Close: "11:30"}, {Open: "13:00", Close: "15:00"}}
	exchanges := []model.Exchange{
		{Code: "SH", Name: "上海证券交易所", TimeZone: "Asia/Shanghai", Sessions: mainland},
		{Code: "SZ", Name: "深圳证券交易所", TimeZone: "Asia/Shanghai", Sessions: mainland},
		{Code: "HK", Name: "港股", TimeZone: "Asia/Hong_Kong", Sessions: []model.TradingSession{{Open: "09:30", Close: "12:00"}, {Open: "13:00", Close: "16:00"}}},
		{Code: "US", Name: "美股", TimeZone: "America/New_York", Sessions: []model.TradingSession{{Open: "09:30", Close: "16:00"}}},
	}
	return conn.Clauses(clause.OnConflict{DoNothing: true}).Create(&exchanges).Error
}
