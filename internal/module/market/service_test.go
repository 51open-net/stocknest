package market

import (
	"errors"
	"slices"
	"testing"
)

func TestParseSort(t *testing.T) {
	for _, tc := range []struct {
		expr string
		want Sort
	}{
		{"", nil},
		{" , ", nil},
		{"market", Sort{{Field: SortMarket}}},
		{"-market", Sort{{Field: SortMarket, Descending: true}}},
		{"collection,-market", Sort{{Field: SortCollection}, {Field: SortMarket, Descending: true}}},
		{" symbol , -market ", Sort{{Field: SortSymbol}, {Field: SortMarket, Descending: true}}},
	} {
		got, err := ParseSort(tc.expr, SortSymbol, SortMarket, SortCollection)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Fatalf("%q: got %v, %v, want %v", tc.expr, got, err, tc.want)
		}
	}
	for _, expr := range []string{"price", "-", "--symbol", "+symbol", "symbol,-symbol", "symbol,price"} {
		if _, err := ParseSort(expr, SortSymbol, SortMarket, SortCollection); !errors.Is(err, ErrSort) {
			t.Fatalf("accepted %q", expr)
		}
	}
}
