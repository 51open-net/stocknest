package model

import "github.com/51open-net/stocknest/pkg/db"

// TradingSession uses exchange-local wall times in HH:MM format.
type TradingSession struct {
	Open  string `json:"open"`
	Close string `json:"close"`
}

type Exchange struct {
	ID       int64            `gorm:"primaryKey;autoIncrement"`
	Code     string           `gorm:"size:12;not null;uniqueIndex:uk_code"`
	Name     string           `gorm:"size:64;not null"`
	TimeZone string           `gorm:"size:64;not null"`
	Sessions []TradingSession `gorm:"serializer:json;type:json;not null"`
}

func (Exchange) TableName() string { return "market_exchanges" }

type ExchangeFilter struct {
	ID   db.F[int64]
	Code db.F[string]
}
