package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/internal/module/market/service/provider"
)

type orderedProvider struct {
	name string
	err  error
	rows []model.MinuteKLine
	seen *[]string
}

func (p orderedProvider) Name() string { return p.name }

func (p orderedProvider) FetchMinutes(context.Context, *model.Stock, time.Time, time.Time, int) ([]model.MinuteKLine, error) {
	*p.seen = append(*p.seen, p.name)
	return p.rows, p.err
}

var _ provider.Provider = orderedProvider{}

func TestMinuteSyncUsesExchangeSourceOrder(t *testing.T) {
	s, conn := testService(t)
	ctx := t.Context()
	stock := testStock(t, conn, "SH.600519")
	seen := []string{}
	at := time.Date(2025, 1, 6, 9, 30, 0, 0, beijing).UTC()
	s.providers = []provider.Provider{
		orderedProvider{name: "primary", err: market.ErrUnavailable, seen: &seen},
		orderedProvider{name: "backup", rows: []model.MinuteKLine{{StockID: stock.ID, OpenTime: at, Close: "12", Volume: 1, Source: "backup"}}, seen: &seen},
	}
	if _, err := s.SetExchangeSettings(ctx, "SH", []model.TradingSession{{Open: "09:30", Close: "15:00"}}, "primary", []string{"backup"}); err != nil {
		t.Fatal(err)
	}
	result := s.syncMinutes(ctx, stock, at, at, 1)
	if result.Err != nil || result.Source != "backup" || result.Count != 1 || !slices.Equal(seen, []string{"primary", "backup"}) {
		t.Fatalf("result=%+v seen=%v", result, seen)
	}
}

func TestMinuteSync(t *testing.T) {
	s, db := testService(t)
	ctx := t.Context()
	stock := testStock(t, db, "SH.600519")
	testStock(t, db, "US.AAPL")
	if _, err := s.SetStockCollection(ctx, "AAPL", false); err != nil {
		t.Fatal(err)
	}
	const data = `{"rc":0,"data":{"code":"600519","market":1,"trends":["2025-01-06 09:30,0.00,12,12,12,30","2025-01-06 09:31,12,13,13,11,10","2025-01-06 09:32,13,14,14,12,15"]}}`
	reply := data
	calls := 0
	days := "5"
	s.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.Host != "push2his.eastmoney.com" {
			return nil, market.ErrUnavailable
		}
		query := req.URL.Query()
		if query.Get("secid") != "1.600519" || query.Get("ndays") != days {
			t.Fatalf("query %s", query)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})
	at := time.Date(2025, 1, 6, 9, 30, 0, 0, beijing)
	end := at.Add(time.Minute)
	result := s.syncMinutes(ctx, stock, at, end, 5)
	if result.Err != nil || result.Count != 2 || !result.First.Equal(at) || !result.Last.Equal(end) {
		t.Fatalf("%+v", result)
	}
	reply = strings.Replace(data, "13,13,11,10", "12.5,13,11,11", 1)
	result = s.syncMinutes(ctx, stock, end, end, 5)
	if result.Err != nil || result.Count != 1 {
		t.Fatalf("%+v", result)
	}
	var rows []model.MinuteKLine
	if err := db.Order("open_time").Find(&rows).Error; err != nil || len(rows) != 2 || rows[0].OpenTime != at.UTC() || rows[0].Open != nil || rows[1].Close != "12.5" || rows[1].Volume != 11 {
		t.Fatalf("%+v %v", rows, err)
	}
	var stored string
	if err := db.Raw("SELECT MIN(open_time) FROM market_kline_minute").Scan(&stored).Error; err != nil || stored != "2025-01-06 01:30:00" {
		t.Fatalf("stored open_time = %q, err = %v", stored, err)
	}
	reply = strings.Replace(data, "600519", "600000", 1)
	result = s.syncMinutes(ctx, stock, at, end, 5)
	if result.Err == nil {
		t.Fatalf("%+v", result)
	}
	reply = data
	days = "1"
	calls = 0
	s.syncEnabledStocks(ctx, slog.Default(), at.Add(3*time.Minute), at.Add(3*time.Minute))
	last, err := s.lastMinute(ctx, stock.ID)
	if err != nil || calls != 1 || !last.Equal(at.Add(2*time.Minute)) {
		t.Fatalf("%v calls=%d err=%v", last, calls, err)
	}
	if _, err := s.SetStockCollection(ctx, stock.Symbol, false); err != nil {
		t.Fatal(err)
	}
	s.syncEnabledStocks(ctx, slog.Default(), at, at)
	if calls != 1 {
		t.Fatal("scheduled disabled stock")
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	s.RunMinuteSync(ctx, slog.Default())
}

func TestPullMinutesUsesEnabledStocks(t *testing.T) {
	s, conn := testService(t)
	ctx := t.Context()
	stock := testStock(t, conn, "SH.600519")
	stock2 := testStock(t, conn, "SH.600000")
	testStock(t, conn, "US.AAPL")
	if _, err := s.SetStockCollection(ctx, "AAPL", false); err != nil {
		t.Fatal(err)
	}
	const data = `{"rc":0,"data":{"code":"600519","market":1,"trends":["2025-01-06 09:30,0.00,12,12,12,30","2025-01-06 09:31,12,13,13,11,10"]}}`
	calls := 0
	s.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.Host != "push2his.eastmoney.com" {
			return nil, market.ErrUnavailable
		}
		if req.URL.Query().Get("ndays") != "5" {
			t.Fatalf("unexpected query: %s", req.URL.RawQuery)
		}
		response := data
		switch req.URL.Query().Get("secid") {
		case "1.600519":
		case "1.600000":
			response = strings.Replace(data, "600519", "600000", 1)
		default:
			t.Fatalf("unexpected query: %s", req.URL.RawQuery)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(response))}, nil
	})
	start := time.Date(2025, 1, 6, 9, 30, 0, 0, beijing)
	results, err := s.PullMinutes(ctx, 1, "600519", start, start.Add(time.Minute))
	if err != nil || len(results) != 1 || results[0].Count != 2 || calls != 1 || results[0].Symbol != stock.Symbol {
		t.Fatalf("results=%+v err=%v calls=%d", results, err, calls)
	}
	results, err = s.PullMinutes(ctx, 1, stock.Symbol+","+stock2.Symbol, start, start.Add(time.Minute))
	seen := map[string]bool{}
	for _, result := range results {
		seen[result.Symbol] = result.Count == 2
	}
	if err != nil || len(results) != 2 || !seen[stock.Symbol] || !seen[stock2.Symbol] || calls != 3 {
		t.Fatalf("multiple results=%+v err=%v calls=%d", results, err, calls)
	}
	if _, err := s.PullMinutes(ctx, 1, "AAPL", start, start); !errors.Is(err, market.ErrSymbol) {
		t.Fatalf("disabled stock error = %v", err)
	}
	if _, err := s.PullMinutes(ctx, 1, "600519", start.Add(time.Second), start); !errors.Is(err, market.ErrRange) {
		t.Fatalf("invalid range error = %v", err)
	}
}

func TestSessionActive(t *testing.T) {
	s, conn := testService(t)
	hours, err := s.schedules(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		symbol, when string
		want         bool
	}{
		{"SH.600519", "2025-01-06 09:30", true},
		{"SZ.000001", "2025-01-06 12:15", false},
		{"HK.00700", "2025-01-06 16:25", true},
		{"US.AAPL", "2025-01-06 21:30", false},
		{"US.AAPL", "2025-07-07 21:30", true},
		{"US.AAPL", "2025-07-12 02:00", true},
		{"US.AAPL", "2025-07-12 22:00", false},
	} {
		at, err := time.ParseInLocation("2006-01-02 15:04", tc.when, beijing)
		if err != nil || hours[testExchangeID(t, conn, symbolExchange(tc.symbol))].sessionActive(at) != tc.want {
			t.Errorf("%+v %v", tc, err)
		}
	}
}

func TestMinuteFallback(t *testing.T) {
	s, db := testService(t)
	ctx := t.Context()
	s.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "push2his.eastmoney.com" {
			return nil, io.EOF
		}
		const body = `{"code":0,"data":{"usAAPL":{"data":{"date":"20250707","data":["0930 120 230","0931 121 241"]}}}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	at := time.Date(2025, 7, 7, 21, 31, 0, 0, beijing)
	stock := testStock(t, db, "US.AAPL")
	pull := func() {
		t.Helper()
		r := s.syncMinutes(ctx, stock, at, at, 5)
		if r.Err != nil || r.Count != 1 || r.Source != "tencent" {
			t.Fatalf("%+v", r)
		}
	}
	pull()
	pull()
	var row model.MinuteKLine
	if err := db.First(&row).Error; err != nil || row.Volume != 11 || row.Open != nil || row.Close != "121" {
		t.Fatalf("%+v %v", row, err)
	}
	high := "123"
	row.High = &high
	row.Source = "eastmoney"
	row.Close = "122"
	row.Volume = 15
	if err := s.minutes.SaveMinutes(ctx, []model.MinuteKLine{row}); err != nil {
		t.Fatal(err)
	}
	pull()
	var after model.MinuteKLine
	if err := db.First(&after).Error; err != nil || after.Volume != 15 || after.Close != "122" || after.High == nil || *after.High != "123" {
		t.Fatalf("%+v %v", after, err)
	}
}

func TestMinuteLive(t *testing.T) {
	if os.Getenv("TEST_MINUTE_LIVE") != "1" {
		t.Skip("set TEST_MINUTE_LIVE=1 to test public minute data")
	}
	s, conn := testService(t)
	for _, symbol := range []string{"SH.600519", "HK.00700", "US.AAPL"} {
		result := s.syncMinutes(t.Context(), testStock(t, conn, symbol), time.Time{}, time.Now(), 5)
		if result.Err != nil || result.Count == 0 {
			t.Errorf("%+v", result)
			continue
		}
		t.Logf("%s %d %v %v", symbol, result.Count, result.First, result.Last)
	}
}
