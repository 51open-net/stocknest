package model

import (
	"time"
	_ "time/tzdata"

	"github.com/51open-net/stocknest/pkg/db"
)

var (
	china      = time.FixedZone("CST", 8*3600)
	newYork, _ = time.LoadLocation("America/New_York")
)

func ExchangeZone(currency string) *time.Location {
	if currency == "USD" {
		return newYork
	}
	return china
}

// Quote is a shared snapshot unique by symbol and UTC quote time.
type Quote struct {
	ID            int64     `gorm:"primaryKey;autoIncrement"`
	Symbol        string    `gorm:"size:16;not null;uniqueIndex:uk_symbol_open_time,priority:1"`
	OpenTime      time.Time `gorm:"type:datetime;not null;serializer:market_utc;uniqueIndex:uk_symbol_open_time,priority:2"`
	Name          string    `gorm:"size:128;not null"`
	Currency      string    `gorm:"size:3;not null"`
	Price         string    `gorm:"type:decimal(22,6);not null"`
	PreviousClose string    `gorm:"type:decimal(22,6);not null"`
	Open          string    `gorm:"type:decimal(22,6);not null"`
	High          string    `gorm:"type:decimal(22,6);not null"`
	Low           string    `gorm:"type:decimal(22,6);not null"`
	ChangePercent string    `gorm:"type:decimal(22,6);not null"`
	Volume        int64     `gorm:"not null"`
	CreatedAt     time.Time
}

func (Quote) TableName() string { return "market_quotes" }

type QuoteFilter struct {
	ID       db.F[int64]
	Symbol   db.F[string]
	OpenTime db.F[string]
}

// ListQuotesRequest selects the quote rows to return.
type ListQuotesRequest struct {
	// Count asks for the total number of matching rows.
	Count bool
	// Page and PageSize select a page of rows. A PageSize of zero returns
	// every matching row.
	Page     int
	PageSize int
}
