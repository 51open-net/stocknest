package model

import "github.com/51open-net/stocknest/pkg/db"

// TradingSession uses exchange-local wall times in HH:MM format.
type TradingSession struct {
	Open  string `json:"open"`
	Close string `json:"close"`
}

type Exchange struct {
	ID                int64            `gorm:"primaryKey;autoIncrement"`
	Code              string           `gorm:"size:12;not null;uniqueIndex:uk_code"`
	Name              string           `gorm:"size:64;not null"`
	TimeZone          string           `gorm:"size:64;not null"`
	Sessions          []TradingSession `gorm:"serializer:json;type:json;not null"`
	PrimarySource     string           `gorm:"size:32;not null;default:eastmoney"`
	BackupSources     []string         `gorm:"serializer:json;type:json;not null"`
	SourcesConfigured bool             `gorm:"not null;default:false"`
}

// DefaultSources preserves the provider order used before source settings were
// stored on each exchange.
func DefaultSources() (string, []string) {
	return "eastmoney", []string{"yahoo", "tencent"}
}

func (Exchange) TableName() string { return "market_exchanges" }

type ExchangeFilter struct {
	ID   db.F[int64]
	Code db.F[string]
}

// ListExchangesRequest selects the exchange rows to return.
type ListExchangesRequest struct {
	// Count asks for the total number of matching rows.
	Count bool
	// Page and PageSize select a page of rows. A PageSize of zero returns
	// every matching row.
	Page     int
	PageSize int
}
