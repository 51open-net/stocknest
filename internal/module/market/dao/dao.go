package dao

import (
	"gorm.io/gorm"

	"github.com/51open-net/stocknest/internal/module/market/model"
)

// Migrate prepares the watchlist, quote and K-line tables.
func Migrate(conn *gorm.DB) error {
	return conn.AutoMigrate(&model.Watch{}, &model.Quote{}, &model.MinuteKLine{}, &model.HourKLine{}, &model.DayKLine{})
}
