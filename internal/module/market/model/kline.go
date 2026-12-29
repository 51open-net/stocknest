package model

import (
	"time"

	"github.com/51open-net/stocknest/pkg/db"
)

// KLineFilter uses UTC DATETIME text for the market_utc columns.
type KLineFilter struct {
	ID       db.F[int64]
	StockID  db.F[int64]
	OpenTime db.F[string]
}

// MinuteKLine uses the provider's minute label in UTC.
// The DAO creates the (stock_id, open_time) unique index for each period.
type MinuteKLine struct {
	ID       int64     `gorm:"primaryKey;autoIncrement"`
	Stock    *Stock    `gorm:"foreignKey:StockID"`
	StockID  int64     `gorm:"not null"`
	OpenTime time.Time `gorm:"type:datetime;not null;serializer:market_utc"`
	Open     *string   `gorm:"type:decimal(22,6)"`
	High     *string   `gorm:"type:decimal(22,6)"`
	Low      *string   `gorm:"type:decimal(22,6)"`
	Source   string    `gorm:"size:16;not null"`
	Close    string    `gorm:"type:decimal(22,6);not null"`
	Volume   int64     `gorm:"not null"`
}

func (MinuteKLine) TableName() string { return "market_kline_minute" }

// HourKLine starts at the exchange's local clock hour, stored in UTC.
type HourKLine MinuteKLine

func (HourKLine) TableName() string { return "market_kline_hour" }

// DayKLine starts at the exchange's local midnight, stored in UTC.
type DayKLine MinuteKLine

func (DayKLine) TableName() string { return "market_kline_day" }
