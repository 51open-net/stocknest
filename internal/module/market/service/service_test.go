package service

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/samber/do/v2"
	"golang.org/x/text/encoding/simplifiedchinese"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/dao"
	"github.com/51open-net/stocknest/internal/module/market/model"
)

type transport func(*http.Request) (*http.Response, error)

func (fn transport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func testService(t *testing.T) (*Service, *gorm.DB) {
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
	i := do.New()
	t.Cleanup(func() { i.Shutdown() })
	do.ProvideValue(i, db)
	do.ProvideValue(i, slog.New(slog.DiscardHandler))
	do.Provide(i, New)
	s, err := do.Invoke[market.Service](i)
	if err != nil {
		t.Fatal(err)
	}
	return s.(*Service), db
}

func testExchangeID(t *testing.T, conn *gorm.DB, code string) int64 {
	t.Helper()
	var e model.Exchange
	if err := conn.First(&e, "code = ?", code).Error; err != nil {
		t.Fatal(err)
	}
	return e.ID
}

func testStock(t *testing.T, conn *gorm.DB, symbol string) *model.Stock {
	t.Helper()
	row := &model.Stock{Symbol: symbol, Name: symbol, ExchangeID: testExchangeID(t, conn, symbolExchange(symbol))}
	if err := conn.Create(row).Error; err != nil {
		t.Fatal(err)
	}
	return row
}

func fixture(key, code, at, price string) string {
	f := make([]string, 35)
	f[1], f[2], f[3], f[4], f[5], f[6] = "测试股票", code, price, "12.50", "12.30", "1234.0"
	f[30], f[32], f[33], f[34] = at, "-0.80", "12.80", "12.20"
	return "v_" + key + `="` + strings.Join(f, "~") + `";` + "\n"
}

func TestStockCatalog(t *testing.T) {
	ctx := t.Context()
	s, conn := testService(t)
	var pulls int
	s.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		pulls++
		if req.URL.Path != "/q=hk00700" {
			t.Fatalf("unexpected pull: %s", req.URL.Path)
		}
		body, err := simplifiedchinese.GBK.NewEncoder().String(fixture("hk00700", "00700", "2026/12/28 16:08:10", "12.45"))
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	if _, err := s.AddStock(ctx, "123"); !errors.Is(err, market.ErrSymbol) {
		t.Fatal(err)
	}
	preview, err := s.PreviewStock(ctx, " 00700 ")
	if err != nil || preview.ID != 0 || preview.Symbol != "HK.00700" || preview.Name != "测试股票" || preview.Currency != "HKD" || pulls != 1 {
		t.Fatalf("preview: %+v, %v, pulls=%d", preview, err, pulls)
	}
	for _, table := range []string{"market_stocks", "market_quotes"} {
		var count int64
		if err := conn.Table(table).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("after preview %s: count=%d, %v", table, count, err)
		}
	}
	for _, code := range []string{" 00700 ", "hk.00700"} {
		stock, err := s.AddStock(ctx, code)
		if err != nil || !stock.CollectionEnabled || stock.ID <= 0 || stock.ExchangeID != testExchangeID(t, conn, "HK") || stock.Symbol != "HK.00700" || stock.Name != "测试股票" || stock.Currency != "HKD" {
			t.Fatalf("add: %+v, %v", stock, err)
		}
	}
	rows, _, err := s.ListStocks(ctx, &model.ListStocksRequest{})
	if err != nil || len(rows) != 1 || rows[0].Symbol != "HK.00700" || pulls != 2 {
		t.Fatalf("list: %+v, %v, pulls=%d", rows, err, pulls)
	}
	existing, err := s.PreviewStock(ctx, "hk.00700")
	if err != nil || existing.ID != rows[0].ID || pulls != 2 {
		t.Fatalf("preview duplicate: %+v, %v, pulls=%d", existing, err, pulls)
	}
	for table, want := range map[string]int64{"market_stocks": 1, "market_quotes": 0} {
		var count int64
		if err := conn.Table(table).Count(&count).Error; err != nil || count != want {
			t.Fatalf("%s: count=%d, %v", table, count, err)
		}
	}
}

func TestStockCollectionSwitch(t *testing.T) {
	ctx := t.Context()
	s, conn := testService(t)
	testStock(t, conn, "US.AAPL")
	if _, err := s.SetStockCollection(ctx, "MSFT", true); !errors.Is(err, market.ErrSymbol) {
		t.Fatalf("missing symbol: %v", err)
	}
	for _, enabled := range []bool{false, false, true} {
		got, err := s.SetStockCollection(ctx, "aapl", enabled)
		if err != nil || got.CollectionEnabled != enabled {
			t.Fatalf("set: %+v %v", got, err)
		}
		if err := dao.Migrate(conn); err != nil {
			t.Fatal(err)
		}
		stock, err := s.AddStock(ctx, "AAPL")
		if err != nil || stock.CollectionEnabled != enabled {
			t.Fatalf("duplicate add: %+v %v", stock, err)
		}
		rows, err := s.collectionStocks(ctx)
		if err != nil || (len(rows) == 1) != enabled {
			t.Fatalf("collection: %v %v", rows, err)
		}
	}
}

func TestDeleteStock(t *testing.T) {
	ctx := t.Context()
	s, conn := testService(t)
	stock := testStock(t, conn, "US.AAPL")
	at := time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)
	quote := model.Quote{Symbol: stock.Symbol, OpenTime: at, Name: stock.Name, Currency: stock.Currency, Price: "10", PreviousClose: "9", Open: "10", High: "11", Low: "9", ChangePercent: "1", Volume: 1}
	if err := conn.Create(&quote).Error; err != nil {
		t.Fatal(err)
	}
	for _, row := range []any{
		&model.MinuteKLine{StockID: stock.ID, OpenTime: at, Source: "test", Close: "10", Volume: 1},
		&model.HourKLine{StockID: stock.ID, OpenTime: at, Source: "test", Close: "10", Volume: 1},
		&model.DayKLine{StockID: stock.ID, OpenTime: at, Source: "test", Close: "10", Volume: 1},
		&model.TaskItem{Symbol: stock.Symbol, Task: "minutes", Attempt: at},
	} {
		if err := conn.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}

	if err := s.DeleteStock(ctx, " aapl "); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"market_stocks", "market_quotes", "market_kline_minute", "market_kline_hour", "market_kline_day", "market_task_items"} {
		var count int64
		if err := conn.Table(table).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("%s count=%d, err=%v", table, count, err)
		}
	}
	if err := s.DeleteStock(ctx, stock.Symbol); !errors.Is(err, market.ErrSymbol) {
		t.Fatalf("missing stock error = %v", err)
	}
}

func TestBadQuotes(t *testing.T) {
	s, _ := testService(t)
	ctx := t.Context()
	body := ""
	status := 200
	s.client.Transport = transport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	for _, code := range []string{"", "123", "SZ.600519", "600519,sh600000", "AAPL?", "/"} {
		if _, err := s.AddStock(ctx, code); !errors.Is(err, market.ErrSymbol) {
			t.Errorf("accepted %q", code)
		}
	}
	for _, invalid := range []string{"", `v_usAAPL="short";`, fixture("usAAPL", "AAPL.OQ", "bad", "5"), fixture("usAAPL", "AAPL.OQ", "2026-12-24 13:00:01", "NaN"), fixture("usAAPL", "AAPL.OQ", "2026-12-24 13:00:01", "0")} {
		body = invalid
		if _, err := s.AddStock(ctx, "AAPL"); !errors.Is(err, market.ErrUnavailable) {
			t.Errorf("accepted %q", invalid)
		}
	}
	symbols, _, err := s.ListStocks(ctx, &model.ListStocksRequest{})
	if err != nil || len(symbols) != 0 {
		t.Fatalf("bad stock %v %v", symbols, err)
	}
	body = fixture("usAAPL", "AAPL.OQ", "2026-07-07 13:00:01", "12.4")
	body, err = simplifiedchinese.GBK.NewEncoder().String(body)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddStock(ctx, "aapl"); err != nil {
		t.Fatal(err)
	}
}

func TestTencentLive(t *testing.T) {
	if os.Getenv("TEST_TENCENT_LIVE") != "1" {
		t.Skip("set TEST_TENCENT_LIVE=1 to request public quotes")
	}
	s, _ := testService(t)
	ctx := t.Context()
	symbols := []string{"SH.600519", "SZ.000001", "HK.00700", "US.AAPL"}
	quotes, err := s.fetch(ctx, symbols)
	if err != nil {
		t.Fatal(err)
	}
	for _, symbol := range symbols {
		q, ok := quotes[symbol]
		if !ok {
			t.Fatalf("missing %s", symbol)
		}
		stock, err := s.stockForQuote(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.stocks.Create(ctx, stock); err != nil {
			t.Fatal(err)
		}
		if err := s.quotes.SaveQuotes(ctx, []model.Quote{q}); err != nil {
			t.Fatal(err)
		}
	}
	rows, _, err := s.ListQuotes(ctx, &model.ListQuotesRequest{})
	if err != nil || len(rows) != len(symbols) {
		t.Fatalf("quotes %v %v", rows, err)
	}
	for _, q := range rows {
		t.Log(q.Symbol, q.Name, q.Price, q.Currency)
	}
}

func TestListStocksOrder(t *testing.T) {
	ctx := t.Context()
	s, conn := testService(t)
	for _, row := range []model.Stock{
		{Symbol: "US.AAPL", Name: "Apple", CollectionEnabled: true},
		{Symbol: "SH.600519", Name: "贵州茅台", CollectionEnabled: false},
		{Symbol: "HK.00700", Name: "腾讯控股", CollectionEnabled: true},
	} {
		enabled, symbol := row.CollectionEnabled, row.Symbol
		row.ExchangeID = testExchangeID(t, conn, symbolExchange(symbol))
		if err := conn.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
		// The column default is true and GORM writes it back after insert, so
		// store the intended flag explicitly.
		if err := conn.Model(&model.Stock{}).Where("symbol = ?", symbol).
			Update("collection_enabled", enabled).Error; err != nil {
			t.Fatal(err)
		}
	}
	// The database orders market names by its own collation, so derive the
	// expected market order from the stored names instead of hard-coding it.
	var exchanges []model.Exchange
	if err := conn.Find(&exchanges).Error; err != nil {
		t.Fatal(err)
	}
	sort.Slice(exchanges, func(a, b int) bool { return exchanges[a].Name < exchanges[b].Name })
	byCode := map[string]string{"SH": "SH.600519", "HK": "HK.00700", "US": "US.AAPL"}
	marketOrder := make([]string, 0, len(byCode))
	for _, e := range exchanges {
		if symbol, ok := byCode[e.Code]; ok {
			marketOrder = append(marketOrder, symbol)
		}
	}
	marketDesc := slices.Clone(marketOrder)
	slices.Reverse(marketDesc)
	// Only the requested fields order the rows, so rows that tie on all of them
	// may come back in any order. Each group below must stay contiguous and the
	// groups must appear in the given order.
	for _, tc := range []struct {
		name, sortBy string
		want         [][]string
	}{
		{"symbol", "symbol", [][]string{{"HK.00700"}, {"SH.600519"}, {"US.AAPL"}}},
		{"symbol desc", "-symbol", [][]string{{"US.AAPL"}, {"SH.600519"}, {"HK.00700"}}},
		{"collection", "collection", [][]string{{"SH.600519"}, {"HK.00700", "US.AAPL"}}},
		{"collection desc", "-collection", [][]string{{"HK.00700", "US.AAPL"}, {"SH.600519"}}},
		{"market", "market", eachSymbol(marketOrder)},
		{"market desc", "-market", eachSymbol(marketDesc)},
		{"multiple", "collection,-market", [][]string{{"SH.600519"}, {"US.AAPL"}, {"HK.00700"}}},
		{"multiple with spaces", " collection , -market ", [][]string{{"SH.600519"}, {"US.AAPL"}, {"HK.00700"}}},
		{"unsupported field", "symbol,price", [][]string{{"HK.00700"}, {"SH.600519"}, {"US.AAPL"}}},
		{"unsupported field desc", "-price,-symbol", [][]string{{"US.AAPL"}, {"SH.600519"}, {"HK.00700"}}},
	} {
		rows, _, err := s.ListStocks(ctx, &model.ListStocksRequest{SortBy: tc.sortBy})
		if err != nil || len(rows) != 3 {
			t.Fatalf("%s: %v %v", tc.name, rows, err)
		}
		checkGroups(t, tc.name, stockSymbols(rows), tc.want)
	}
	// Without a supported field the database returns the rows in its own order.
	for _, sortBy := range []string{"", "price"} {
		if rows, _, err := s.ListStocks(ctx, &model.ListStocksRequest{SortBy: sortBy}); err != nil || len(rows) != 3 {
			t.Fatalf("%q: %v %v", sortBy, rows, err)
		}
	}
}

func stockSymbols(rows []*model.Stock) []string {
	symbols := make([]string, 0, len(rows))
	for _, row := range rows {
		symbols = append(symbols, row.Symbol)
	}
	return symbols
}

func eachSymbol(symbols []string) [][]string {
	groups := make([][]string, 0, len(symbols))
	for _, symbol := range symbols {
		groups = append(groups, []string{symbol})
	}
	return groups
}

// checkGroups asserts that got holds every group contiguously and in order,
// without assuming an order inside a group.
func checkGroups(t *testing.T, name string, got []string, want [][]string) {
	t.Helper()
	total := 0
	for _, group := range want {
		if len(got[total:]) < len(group) {
			t.Fatalf("%s: got %v, want groups %v", name, got, want)
		}
		segment := slices.Clone(got[total : total+len(group)])
		expected := slices.Clone(group)
		slices.Sort(segment)
		slices.Sort(expected)
		if !slices.Equal(segment, expected) {
			t.Fatalf("%s: got %v, want groups %v", name, got, want)
		}
		total += len(group)
	}
	if total != len(got) {
		t.Fatalf("%s: got %v, want groups %v", name, got, want)
	}
}

func TestListStocksCount(t *testing.T) {
	ctx := t.Context()
	s, conn := testService(t)
	for _, symbol := range []string{"US.AAPL", "SH.600519"} {
		testStock(t, conn, symbol)
	}
	rows, total, err := s.ListStocks(ctx, &model.ListStocksRequest{Count: true})
	if err != nil || len(rows) != 2 || total != 2 {
		t.Fatalf("counted list: %d rows, total %d, err %v", len(rows), total, err)
	}
	rows, total, err = s.ListStocks(ctx, &model.ListStocksRequest{})
	if err != nil || len(rows) != 2 || total != 0 {
		t.Fatalf("uncounted list: %d rows, total %d, err %v", len(rows), total, err)
	}
	rows, total, err = s.ListStocks(ctx, &model.ListStocksRequest{Count: true, Page: 2, PageSize: 1})
	if err != nil || len(rows) != 1 || total != 2 {
		t.Fatalf("paged list: %d rows, total %d, err %v", len(rows), total, err)
	}
}
