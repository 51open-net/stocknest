package service

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/51open-net/stocknest/internal/module/market"
)

func TestSearchStocks(t *testing.T) {
	const response = `v_hint="sh~601988~\u4e2d\u56fd\u94f6\u884c~zgyh~GP-A^hk~03988~中国银行~zgyh~GP^hk~03988~重复~zgyh~GP^us~bachy.ps~中国银行~zgyh~GP^sh~000001~上证指数~sz~ZS^hk~13005~权证~qz~QZ^sz~601988~错误市场~x~GP";`
	s := &Service{logger: slog.New(slog.DiscardHandler), client: &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Query().Get("q") != "中国银行" || req.URL.Query().Get("t") != "all" {
			t.Fatalf("unexpected search %s", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}, nil
	})}}
	for _, bad := range []string{" ", strings.Repeat("中", 65)} {
		if _, err := s.SearchStocks(t.Context(), bad); !errors.Is(err, market.ErrStockName) {
			t.Fatalf("search %q: %v", bad, err)
		}
	}
	got, err := s.SearchStocks(t.Context(), " 中国银行 ")
	want := []market.StockMatch{
		{Symbol: "SH.601988", Name: "中国银行"},
		{Symbol: "HK.03988", Name: "中国银行"},
		{Symbol: "US.BACHY", Name: "中国银行"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("matches: %+v, %v", got, err)
	}
	if got, err := parseStockMatches(`v_hint="N";`); err != nil || len(got) != 0 {
		t.Fatalf("no results: %+v, %v", got, err)
	}
	if _, err := parseStockMatches("invalid"); err == nil {
		t.Fatal("accepted invalid response")
	}
}

func TestTencentSearchLive(t *testing.T) {
	if os.Getenv("TEST_TENCENT_LIVE") != "1" {
		t.Skip("set TEST_TENCENT_LIVE=1 to search public stocks")
	}
	s, _ := testService(t)
	got, err := s.SearchStocks(t.Context(), "中国银行")
	for _, symbol := range []string{"SH.601988", "HK.03988"} {
		if err != nil || !slices.Contains(got, market.StockMatch{Symbol: symbol, Name: "中国银行"}) {
			t.Fatalf("matches: %+v, %v", got, err)
		}
	}
}
