package model

import (
	"time"

	"github.com/51open-net/stocknest/pkg/db"
)

// Stock is shared across accounts.
type Stock struct {
	ID                int64     `gorm:"primaryKey;autoIncrement"`
	ExchangeID        int64     `gorm:"not null;index:idx_exchange_id"`
	Exchange          *Exchange `gorm:"foreignKey:ExchangeID"`
	Symbol            string    `gorm:"size:16;not null;uniqueIndex:uk_symbol"`
	Name              string    `gorm:"size:128;not null"`
	Currency          string    `gorm:"size:3;not null"`
	CollectionEnabled bool      `gorm:"not null;default:true"`
	CreatedAt         time.Time
}

func (Stock) TableName() string { return "market_stocks" }

// StockSortFields lists the columns stock lists can order by. market and
// collection are select aliases, so requests can name them without knowing the
// schema.
var StockSortFields = []string{"symbol", "market", "collection"}

type StockFilter struct {
	ID                db.F[int64]
	ExchangeID        db.F[int64]
	Symbol            db.F[string]
	CollectionEnabled db.F[bool]
}
