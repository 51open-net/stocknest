package market

import (
	"errors"
	"slices"
	"testing"

	"github.com/51open-net/stocknest/internal/module/market/model"
)

func TestParseSort(t *testing.T) {
	for _, tc := range []struct {
		expr string
		want Sort
	}{
		{"", nil},
		{" , ", nil},
		{"market", Sort{{Field: "market"}}},
		{"-market", Sort{{Field: "market", Descending: true}}},
		{"collection,-market", Sort{{Field: "collection"}, {Field: "market", Descending: true}}},
		{" symbol , -market ", Sort{{Field: "symbol"}, {Field: "market", Descending: true}}},
	} {
		got, err := ParseSort(tc.expr, model.StockSortFields...)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Fatalf("%q: got %v, %v, want %v", tc.expr, got, err, tc.want)
		}
	}
	for _, expr := range []string{"price", "-", "--symbol", "+symbol", "symbol,-symbol", "symbol,price"} {
		if _, err := ParseSort(expr, model.StockSortFields...); !errors.Is(err, ErrSort) {
			t.Fatalf("accepted %q", expr)
		}
	}
}
