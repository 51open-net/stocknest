package provider

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/51open-net/stocknest/internal/module/market/model"
)

type yahooTransport func(*http.Request) (*http.Response, error)

func (fn yahooTransport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestYahooFetchMinutes(t *testing.T) {
	start := time.Date(2025, 7, 7, 13, 30, 0, 0, time.UTC)
	end := start.Add(2 * time.Minute)
	client := &http.Client{Transport: yahooTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "query1.finance.yahoo.com" || req.URL.Path != "/v8/finance/chart/AAPL" {
			t.Fatalf("unexpected URL: %s", req.URL)
		}
		if req.URL.Query().Get("interval") != "1m" || req.URL.Query().Get("period1") != "1751895000" || req.URL.Query().Get("period2") != "1751895180" {
			t.Fatalf("unexpected query: %s", req.URL.RawQuery)
		}
		body := `{"chart":{"result":[{"timestamp":[1751895000,1751895060,1751895120],"indicators":{"quote":[{"open":[120,121,null],"high":[121,122,null],"low":[119,120,null],"close":[120.5,121.5,null],"volume":[100,200,null]}]}}],"error":null}}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	rows, err := NewYahoo(client, nil).FetchMinutes(t.Context(), &model.Stock{ID: 7, Symbol: "US.AAPL"}, start, end, 1)
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
	if rows[0].Source != "yahoo" || rows[0].Close != "120.5" || rows[0].Open == nil || *rows[0].Open != "120" || rows[0].Volume != 100 {
		t.Fatalf("first row=%+v", rows[0])
	}
	if !rows[1].OpenTime.Equal(start.Add(time.Minute)) || rows[1].Close != "121.5" {
		t.Fatalf("second row=%+v", rows[1])
	}
}

func TestYahooSkipsNonUS(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: yahooTransport(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, nil
	})}
	_, err := NewYahoo(client, nil).FetchMinutes(t.Context(), &model.Stock{Symbol: "SH.600519"}, time.Now(), time.Now().Add(time.Minute), 1)
	if err == nil || calls != 0 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}
