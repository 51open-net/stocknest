package dao_test

import (
	"path/filepath"
	"strings"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/51open-net/stocknest/internal/module/market/dao"
	"github.com/51open-net/stocknest/internal/module/market/model"
)

func testMarketDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "market.db")))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	if err := dao.Migrate(db); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestMigrateExchangeSessionsToJSON(t *testing.T) {
	db := testMarketDB(t)
	// Recreate the previous column type with a customized trading session.
	if err := db.Migrator().DropTable(&model.Exchange{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE market_exchanges (code text PRIMARY KEY, name text NOT NULL, time_zone text NOT NULL, sessions text NOT NULL)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO market_exchanges VALUES (?, ?, ?, ?)", "US", "US", "America/New_York", `[{"open":"09:30","close":"15:45"}]`).Error; err != nil {
		t.Fatal(err)
	}
	if err := dao.Migrate(db); err != nil {
		t.Fatal(err)
	}
	var columnType string
	if err := db.Raw("SELECT type FROM pragma_table_info('market_exchanges') WHERE name = 'sessions'").Scan(&columnType).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(columnType, "json") {
		t.Fatalf("sessions type = %q, want JSON", columnType)
	}
	var exchange model.Exchange
	if err := db.First(&exchange, "code = ?", "US").Error; err != nil {
		t.Fatal(err)
	}
	if len(exchange.Sessions) != 1 || exchange.Sessions[0] != (model.TradingSession{Open: "09:30", Close: "15:45"}) {
		t.Fatalf("migrated sessions = %+v", exchange.Sessions)
	}
}
