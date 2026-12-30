package provider

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/51open-net/stocknest/internal/module/market/model"
)

type futuTransport func(*http.Request) (*http.Response, error)

func (fn futuTransport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestFutuFetchMinutes(t *testing.T) {
	start := time.Date(2025, 7, 7, 13, 30, 0, 0, time.UTC)
	end := start.Add(time.Minute)
	client := &http.Client{Transport: futuTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "www.futunn.com" || req.URL.Path != "/quote-api/quote-v2/stock/kline" {
			t.Fatalf("unexpected URL: %s", req.URL)
		}
		query := req.URL.Query()
		if query.Get("market") != "us" || query.Get("code") != "AAPL" || query.Get("kline_type") != "K_1M" || query.Get("begin_time") != "2025-07-07 09:30:00" || query.Get("end_time") != "2025-07-07 09:31:00" {
			t.Fatalf("unexpected query: %s", req.URL.RawQuery)
		}
		body := `{"code":0,"data":{"kline_list":[{"time":"2025-07-07 09:30:00","open":"120","high":121,"low":"119","close":120.5,"volume":"100"},{"time":"2025-07-07 09:31:00","open":"121","high":"122","low":"120","close":"121.5","volume":200}]}}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	rows, err := NewFutu(client).FetchMinutes(t.Context(), &model.Stock{ID: 7, Symbol: "US.AAPL"}, start, end, 1)
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
	if rows[0].Source != "futu" || rows[0].Close != "120.5" || rows[0].Open == nil || *rows[0].Open != "120" || rows[0].Volume != 100 {
		t.Fatalf("first row=%+v", rows[0])
	}
	if !rows[1].OpenTime.Equal(start.Add(time.Minute)) || rows[1].Close != "121.5" {
		t.Fatalf("second row=%+v", rows[1])
	}
}

func TestFutuSkipsUnsupportedExchange(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: futuTransport(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, nil
	})}
	_, err := NewFutu(client).FetchMinutes(t.Context(), &model.Stock{Symbol: "JP.7203"}, time.Now(), time.Now().Add(time.Minute), 1)
	if err == nil || calls != 0 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}
