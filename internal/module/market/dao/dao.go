package dao

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/51open-net/stocknest/internal/module/market/model"
)

// Migrate initializes supported markets without overwriting customized hours.
func Migrate(conn *gorm.DB) error {
	if err := conn.AutoMigrate(
		&model.Exchange{},
		&model.Stock{},
		&model.MinuteKLine{},
		&model.HourKLine{},
		&model.DayKLine{},
		&model.Quote{},
		&model.TaskRun{},
		&model.TaskItem{},
		&model.TaskState{},
	); err != nil {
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
	primary, backups := model.DefaultSources()
	exchanges := []model.Exchange{
		{Code: "SH", Name: "上海证券交易所", TimeZone: "Asia/Shanghai", Sessions: mainland, PrimarySource: primary, BackupSources: backups, SourcesConfigured: false},
		{Code: "SZ", Name: "深圳证券交易所", TimeZone: "Asia/Shanghai", Sessions: mainland, PrimarySource: primary, BackupSources: backups, SourcesConfigured: false},
		{Code: "HK", Name: "港股", TimeZone: "Asia/Hong_Kong", Sessions: []model.TradingSession{{Open: "09:30", Close: "12:00"}, {Open: "13:00", Close: "16:00"}}, PrimarySource: primary, BackupSources: backups, SourcesConfigured: false},
		{Code: "US", Name: "美股", TimeZone: "America/New_York", Sessions: []model.TradingSession{{Open: "09:30", Close: "16:00"}}, PrimarySource: primary, BackupSources: backups, SourcesConfigured: false},
	}
	if err := conn.Clauses(clause.OnConflict{DoNothing: true}).Create(&exchanges).Error; err != nil {
		return err
	}
	// Existing installations predate per-exchange source settings. Populate
	// only blank settings so customized provider orders remain untouched.
	var existing []model.Exchange
	if err := conn.Find(&existing).Error; err != nil {
		return err
	}
	for i := range existing {
		if existing[i].PrimarySource != "" && existing[i].BackupSources != nil {
			continue
		}
		if existing[i].PrimarySource == "" {
			existing[i].PrimarySource = primary
		}
		if existing[i].BackupSources == nil {
			existing[i].BackupSources = backups
		}
		if err := conn.Save(&existing[i]).Error; err != nil {
			return err
		}
	}
	return nil
}
