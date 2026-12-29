package dao_test

import (
	"path/filepath"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/51open-net/stocknest/internal/module/market/dao"
	"github.com/51open-net/stocknest/internal/module/market/model"
)

func TestUpgradeStockIDs(t *testing.T) {
	conn, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "legacy.db") + "?_foreign_keys=on"))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := conn.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	exec := func(sql string) {
		t.Helper()
		if err := conn.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE TABLE market_stocks(symbol text PRIMARY KEY, name text, currency text, created_at datetime)")
	exec("INSERT INTO market_stocks VALUES ('US.AAPL','Apple','USD','2025-01-02 12:00:00')")
	tables := []string{"market_kline_minute", "market_kline_hour", "market_kline_day"}
	for _, table := range tables {
		exec("CREATE TABLE " + table + "(id integer PRIMARY KEY,symbol text,open_time datetime,open numeric,high numeric,low numeric,source text,close numeric,volume integer)")
		exec("INSERT INTO " + table + " VALUES (37,'US.AAPL','2025-01-02 12:00:00',1,3,1,'eastmoney',2,55),(43,'HK.00700','2025-01-02 12:00:00',NULL,NULL,NULL,'tencent',4,99)")
	}
	exec("INSERT INTO market_stocks VALUES ('XX.UNKNOWN','Unknown','USD',NULL)")
	if err := dao.Migrate(conn); err == nil {
		t.Fatal("accepted unknown exchange")
	}
	if !conn.Migrator().HasColumn("market_kline_minute", "symbol") || conn.Migrator().HasColumn("market_stocks", "id") {
		t.Fatal("legacy tables were not restored")
	}
	exec("DELETE FROM market_stocks WHERE symbol='XX.UNKNOWN'")
	var appleID int64
	for range 2 {
		if err := dao.Migrate(conn); err != nil {
			t.Fatal(err)
		}
		var stock model.Stock
		if err := conn.Preload("Exchange").First(&stock, "symbol = ?", "US.AAPL").Error; err != nil || stock.ID == 0 || stock.Exchange == nil || stock.Exchange.Code != "US" || stock.Name != "Apple" || stock.CreatedAt.Year() != 2025 || appleID != 0 && stock.ID != appleID {
			t.Fatalf("stock %+v, %v", stock, err)
		}
		appleID = stock.ID
		for _, table := range tables {
			if conn.Migrator().HasColumn(table, "symbol") {
				t.Fatalf("%s still uses symbol", table)
			}
			var n int64
			err := conn.Table(table+" k").Joins("JOIN market_stocks s ON s.id=k.stock_id JOIN market_exchanges e ON s.exchange_id=e.id").Where("(k.id=37 AND k.stock_id=? AND k.close=2 AND k.volume=55) OR (k.id=43 AND s.symbol='HK.00700' AND e.code='HK' AND k.open IS NULL AND k.volume=99)", appleID).Count(&n).Error
			if err != nil || n != 2 {
				t.Fatalf("table %s: matches %d %v", table, n, err)
			}
		}
	}
}
