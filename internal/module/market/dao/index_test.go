package dao_test

import (
	"strings"
	"testing"

	"github.com/51open-net/stocknest/internal/module/market/dao"
	userdao "github.com/51open-net/stocknest/internal/module/user/dao"
)

func TestIndexNamesOnUpgrade(t *testing.T) {
	conn := testMarketDB(t)
	if err := userdao.Migrate(conn); err != nil {
		t.Fatal(err)
	}
	m := conn.Migrator()
	cases := []struct{ table, old, name string }{
		{"market_stocks", "idx_market_stocks_symbol", "uk_symbol"},
		{"market_stocks", "idx_market_stocks_exchange_id", "idx_exchange_id"},
		{"market_quotes", "idx_market_quotes_symbol_open_time", "uk_symbol_open_time"},
		{"market_task_runs", "idx_market_task_runs_instance", "idx_instance"},
		{"market_kline_minute", "idx_market_kline_minute_stock_open_time", "uk_stock_id_open_time_minute"},
		{"user_users", "uk_auth_users_username", "uk_username"},
		{"user_sessions", "idx_auth_sessions_user", "idx_user_id"},
	}
	for _, tc := range cases {
		if err := m.RenameIndex(tc.table, tc.name, tc.old); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := userdao.Migrate(conn); err != nil {
			t.Fatal(err)
		}
		if err := dao.Migrate(conn); err != nil {
			t.Fatal(err)
		}
		for _, tc := range cases {
			if m.HasIndex(tc.table, tc.old) || !m.HasIndex(tc.table, tc.name) {
				t.Errorf("%s: expected %s only", tc.table, tc.name)
			}
		}
	}
	var indexes []struct {
		TableName, Name string
		IsUnique        bool
	}
	if err := conn.Raw(`SELECT t.name AS table_name,i.name,i."unique" AS is_unique
 FROM sqlite_master t JOIN pragma_index_list(t.name) i
 WHERE t.type='table' AND i.origin='c'`).Scan(&indexes).Error; err != nil {
		t.Fatal(err)
	}
	for _, idx := range indexes {
		prefix := "idx_"
		if idx.IsUnique {
			prefix = "uk_"
		}
		if !strings.HasPrefix(idx.Name, prefix) || strings.Contains(idx.Name, idx.TableName) {
			t.Errorf("unexpected index %+v", idx)
		}
	}
}
