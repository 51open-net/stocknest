package dao_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/51open-net/stocknest/internal/module/market"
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

func TestMigrateStockCollection(t *testing.T) {
	db := testMarketDB(t)
	if err := db.Exec("ALTER TABLE market_stocks DROP COLUMN collection_enabled").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO market_stocks (exchange_id, symbol, name, currency) SELECT id, 'US.AAPL', 'Apple', 'USD' FROM market_exchanges WHERE code='US'").Error; err != nil {
		t.Fatal(err)
	}
	for _, want := range []bool{true, false} {
		if err := dao.Migrate(db); err != nil {
			t.Fatal(err)
		}
		var stock model.Stock
		if err := db.First(&stock, "symbol = ?", "US.AAPL").Error; err != nil || stock.CollectionEnabled != want {
			t.Fatalf("migrated stock = %+v, want enabled=%v, err=%v", stock, want, err)
		}
		if want {
			if err := db.Model(&stock).Update("collection_enabled", false).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestMigrateTaskStateID(t *testing.T) {
	db := testMarketDB(t)
	if err := db.Migrator().DropTable(&model.TaskState{}); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`CREATE TABLE market_task_states (instance text PRIMARY KEY, enabled numeric, boot integer,
			heartbeat integer, stopped numeric, last_error integer)`,
		"CREATE INDEX idx_heartbeat ON market_task_states (heartbeat)",
		"INSERT INTO market_task_states VALUES ('a', 1, 10, 30, 1, 20)",
	} {
		if err := db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := dao.Migrate(db); err != nil {
		t.Fatal(err)
	}
	var state model.TaskState
	if err := db.First(&state).Error; err != nil {
		t.Fatal(err)
	}
	want := model.TaskState{ID: state.ID, Instance: "a", Enabled: true, Boot: time.UnixMilli(10).UTC(), Heartbeat: time.UnixMilli(30).UTC(), Stopped: true, LastError: time.UnixMilli(20).UTC()}
	if state.ID <= 0 || state != want {
		t.Fatalf("migrated state = %+v", state)
	}
	if err := dao.Migrate(db); err != nil {
		t.Fatal(err)
	}
	states := dao.NewTaskStateDao(db)
	retry := &model.TaskState{Instance: "a", Boot: time.UnixMilli(10).UTC(), Heartbeat: time.UnixMilli(40).UTC()}
	if err := states.Save(t.Context(), retry); err != nil {
		t.Fatal(err)
	}
	next := &model.TaskState{Instance: "b", Heartbeat: time.UnixMilli(50).UTC()}
	if err := states.Save(t.Context(), next); err != nil {
		t.Fatal(err)
	}
	if next.ID <= state.ID {
		t.Fatalf("new ID = %d, migrated ID = %d", next.ID, state.ID)
	}
	next.Stopped = true
	if err := states.Save(t.Context(), next); err != nil {
		t.Fatal(err)
	}
	var got []model.TaskState
	if err := db.Order("id").Find(&got).Error; err != nil {
		t.Fatal(err)
	}
	want = model.TaskState{ID: state.ID, Instance: "a", Boot: time.UnixMilli(10).UTC(), Heartbeat: time.UnixMilli(40).UTC()}
	if len(got) != 2 || got[0] != want || got[1] != *next {
		t.Fatalf("saved states = %+v", got)
	}
}

func TestMigrateTaskTimes(t *testing.T) {
	db := testMarketDB(t)
	if err := db.Migrator().DropTable(&model.TaskItem{}, &model.TaskRun{}); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		"CREATE TABLE market_task_runs (id integer PRIMARY KEY, scheduled integer, started integer, finished integer)",
		"CREATE TABLE market_task_items (id integer PRIMARY KEY, run_id integer, attempt integer, first integer, last integer, duration integer)",
		"INSERT INTO market_task_runs VALUES (7, 1735689600000, 1735689600123, 0)",
		"INSERT INTO market_task_items VALUES (9, 7, 1735689600124, 1735689540000, 1735689600000, 15)",
	} {
		if err := db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := dao.Migrate(db); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	start := at.Add(123 * time.Millisecond)
	runs := dao.NewTaskRunDao(db)
	rows, total, err := runs.List(t.Context(), market.RunQuery{Start: start.UnixMilli(), End: start.UnixMilli() + 1})
	if err != nil || len(rows) != 1 || total != 1 {
		t.Fatalf("inclusive start: %v total %d %v", rows, total, err)
	}
	if r := rows[0]; r.ID != 7 || r.Scheduled != at || r.Started != start || !r.Finished.IsZero() {
		t.Fatalf("migrated run = %+v", r)
	}
	if rows, total, err := runs.List(t.Context(), market.RunQuery{End: start.UnixMilli()}); err != nil || len(rows) != 0 || total != 0 {
		t.Fatalf("exclusive end: %v total %d %v", rows, total, err)
	}
	var item model.TaskItem
	if err := db.First(&item, 9).Error; err != nil {
		t.Fatal(err)
	}
	if item.RunID != 7 || item.Attempt != start.Add(time.Millisecond) || item.First != at.Add(-time.Minute) || item.Last != at || item.Duration != 15 {
		t.Fatalf("migrated item = %+v", item)
	}
	local := start.In(time.FixedZone("UTC+8", 8*3600))
	if err := db.Create(&model.TaskRun{Started: local}).Error; err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&model.TaskRun{}).Where("started = ? AND finished IS NULL", "2025-01-01 00:00:00.123").Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("UTC rows with NULL finish = %d, %v", count, err)
	}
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
