package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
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
	for _, code := range []string{" 00700 ", "hk.00700"} {
		stock, err := s.AddStock(ctx, code)
		if err != nil || !stock.CollectionEnabled || stock.ID <= 0 || stock.ExchangeID != testExchangeID(t, conn, "HK") || stock.Symbol != "HK.00700" || stock.Name != "测试股票" || stock.Currency != "HKD" {
			t.Fatalf("add: %+v, %v", stock, err)
		}
	}
	rows, err := s.ListStocks(ctx)
	if err != nil || len(rows) != 1 || rows[0].Symbol != "HK.00700" || pulls != 1 {
		t.Fatalf("list: %+v, %v, pulls=%d", rows, err, pulls)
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
		rows, err := s.collectionStocks(ctx, "")
		if err != nil || (len(rows) == 1) != enabled {
			t.Fatalf("collection: %v %v", rows, err)
		}
	}
}

func TestSharedQuotes(t *testing.T) {
	ctx := t.Context()
	s, db := testService(t)
	sh := fixture("sh600519", "600519", "20261228150000", "12.40")
	hk := fixture("hk00700", "00700", "2026/12/28 16:08:10", "12.45")
	body := sh + hk
	var path string
	s.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		path = req.URL.Path
		data, err := simplifiedchinese.GBK.NewEncoder().String(body)
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})
	testStock(t, db, "SH.600519")
	testStock(t, db, "HK.00700")
	if _, err := s.Refresh(ctx, 1); err != nil {
		t.Fatal(err)
	}
	check := func(count int, price string) {
		t.Helper()
		rows, err := s.ListQuotes(ctx)
		if err != nil || len(rows) != count {
			t.Fatalf("list: %v %v", rows, err)
		}
		if count > 0 && !slices.ContainsFunc(rows, func(q model.Quote) bool {
			return q.Symbol == "SH.600519" && q.Name == "测试股票" && q.Price == price && q.Volume == 1234
		}) {
			t.Fatalf("unexpected quotes: %+v", rows)
		}
	}
	check(2, "12.4")
	body = fixture("sh600519", "600519", "20261228150100", "12.55") + fixture("hk00700", "00999", "2026/12/28 16:08:10", "12.45")
	failed, err := s.Refresh(ctx, 1)
	if err != nil || path != "/q=hk00700,sh600519" || !slices.Equal(failed, []string{"HK.00700"}) {
		t.Fatalf("%s %v %v", path, failed, err)
	}
	check(2, "12.55")
	if _, err := s.SetStockCollection(ctx, "00700", false); err != nil {
		t.Fatal(err)
	}
	body = sh
	if _, err := s.Refresh(ctx, 2); err != nil || path != "/q=sh600519" {
		t.Fatalf("refresh: %s %v", path, err)
	}
	check(2, "12.55")
	var count int64
	if err := db.Model(&model.Quote{}).Count(&count).Error; err != nil || count != 3 {
		t.Fatalf("snapshots: %d %v", count, err)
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
	symbols, err := s.ListStocks(ctx)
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
	if _, err := s.Refresh(ctx, 1); err != nil {
		t.Fatal(err)
	}
	status = 503
	failed, err := s.Refresh(ctx, 1)
	if err != nil || !slices.Equal(failed, []string{"US.AAPL"}) {
		t.Fatalf("failed %v %v", failed, err)
	}
	rows, err := s.ListQuotes(ctx)
	if err != nil || len(rows) != 1 || rows[0].OpenTime != time.Date(2026, 7, 7, 17, 0, 1, 0, time.UTC) {
		t.Fatalf("US quote %+v %v", rows, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.Refresh(canceled, 1); !errors.Is(err, context.Canceled) {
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
	rows, err := s.ListQuotes(ctx)
	if err != nil || len(rows) != len(symbols) {
		t.Fatalf("quotes %v %v", rows, err)
	}
	for _, q := range rows {
		t.Log(q.Symbol, q.Name, q.Price, q.Currency)
	}
}
