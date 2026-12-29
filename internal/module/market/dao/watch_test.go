package dao_test

import (
	"testing"
	"time"

	"github.com/51open-net/stocknest/internal/module/market/dao"
	"github.com/51open-net/stocknest/internal/module/market/model"
)

func TestFollowRollsBackOnQuoteFailure(t *testing.T) {
	conn := testMarketDB(t)
	if err := conn.Exec("CREATE TRIGGER reject_quote BEFORE INSERT ON market_quotes BEGIN SELECT RAISE(ABORT, 'rejected'); END").Error; err != nil {
		t.Fatal(err)
	}
	watches := dao.NewWatchDao(conn)
	quote := model.Quote{Symbol: "US.AAPL", OpenTime: time.Unix(1800000000, 0).UTC()}
	var e model.Exchange
	if err := conn.First(&e, "code = ?", "US").Error; err != nil {
		t.Fatal(err)
	}
	if err := watches.Follow(t.Context(), 7, &model.Stock{Symbol: quote.Symbol, ExchangeID: e.ID}, quote); err == nil {
		t.Fatal("expected quote insert to fail")
	}
	if symbols, err := watches.Symbols(t.Context(), 7); err != nil || len(symbols) != 0 {
		t.Fatalf("watch not rolled back: %v, %v", symbols, err)
	}
}
