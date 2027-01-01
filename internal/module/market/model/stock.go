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

// ListStocksRequest selects the catalog rows to return.
type ListStocksRequest struct {
	// SortBy is a comma-separated field list such as "collection,-market".
	// A leading "-" orders descending and unsupported fields are ignored.
	SortBy string
	// Count asks for the total number of matching rows.
	Count bool
	// Page and PageSize select a page of rows. A PageSize of zero returns
	// every matching row.
	Page     int
	PageSize int
}

// ListStockCollectionStatusRequest selects the collection status rows to
// return.
type ListStockCollectionStatusRequest struct {
	// SortBy is a comma-separated field list such as "status,-latest". A
	// leading "-" orders descending and unsupported fields are ignored.
	SortBy string
	// Count asks for the total number of matching rows.
	Count bool
	// Page and PageSize select a page of rows. A PageSize of zero returns
	// every matching row.
	Page     int
	PageSize int
}

type StockFilter struct {
	ID                db.F[int64]
	ExchangeID        db.F[int64]
	Symbol            db.F[string]
	CollectionEnabled db.F[bool]
}
