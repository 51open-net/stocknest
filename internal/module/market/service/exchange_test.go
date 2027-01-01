package service

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/dao"
	"github.com/51open-net/stocknest/internal/module/market/model"
)

func TestExchangeSettings(t *testing.T) {
	s, conn := testService(t)
	ctx := t.Context()
	sessions := []model.TradingSession{{Open: "09:00", Close: "11:30"}, {Open: "12:30", Close: "15:30"}}
	jp := model.Exchange{Code: " jp ", Name: "东京", TimeZone: "Asia/Tokyo", Sessions: sessions}
	e, err := s.AddExchange(ctx, jp)
	if err != nil || e.Code != "JP" {
		t.Fatalf("add exchange: %+v %v", e, err)
	}
	if e.PrimarySource != "eastmoney" || len(e.BackupSources) != 2 || e.SourcesConfigured {
		t.Fatalf("default sources: %+v", e)
	}
	if _, err := s.AddExchange(ctx, jp); !errors.Is(err, market.ErrExchangeExists) {
		t.Fatal(err)
	}
	jp.TimeZone = "Invalid/Zone"
	if _, err := s.AddExchange(ctx, jp); !errors.Is(err, market.ErrExchange) {
		t.Fatal(err)
	}
	if _, err := s.SetTradingHours(ctx, "XX", sessions); !errors.Is(err, market.ErrExchange) {
		t.Fatal(err)
	}
	if _, err := s.SetTradingHours(ctx, "sh", sessions); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetExchangeSettings(ctx, "SH", sessions, "tencent", []string{"eastmoney", "yahoo"}); err != nil {
		t.Fatal(err)
	}
	configured, _, err := s.ListExchanges(ctx, &model.ListExchangesRequest{})
	var sh *model.Exchange
	for _, row := range configured {
		if row.Code == "SH" {
			sh = row
		}
	}
	if err != nil || sh == nil || sh.PrimarySource != "tencent" || !slices.Equal(sh.BackupSources, []string{"eastmoney", "yahoo"}) || !sh.SourcesConfigured {
		t.Fatalf("configured sources: %+v %v", configured, err)
	}
	if _, err := s.SetExchangeSettings(ctx, "SH", sessions, "tencent", []string{"tencent"}); !errors.Is(err, market.ErrDataSources) {
		t.Fatalf("duplicate source accepted: %v", err)
	}
	if _, err := s.SetExchangeSettings(ctx, "SH", sessions, "unknown", nil); !errors.Is(err, market.ErrDataSources) {
		t.Fatalf("unknown source accepted: %v", err)
	}
	for _, rows := range [][]model.TradingSession{
		nil, {{Open: "9:30", Close: "16:00"}}, {{Open: "09:30", Close: "24:00"}},
		{{Open: "10:30", Close: "10:30"}}, {{Open: "14:30", Close: "09:00"}},
		{{Open: "09:00", Close: "11:30"}, {Open: "11:00", Close: "15:00"}},
	} {
		if _, err := s.SetTradingHours(ctx, "SH", rows); !errors.Is(err, market.ErrTradingHours) {
			t.Errorf("accepted %v: %v", rows, err)
		}
	}
	if err := dao.Migrate(conn); err != nil {
		t.Fatal(err)
	}
	rows, _, err := s.ListExchanges(ctx, &model.ListExchangesRequest{})
	if err != nil || len(rows) != 5 {
		t.Fatalf("exchanges: %v %v", rows, err)
	}
	for _, row := range rows {
		if (row.Code == "SH" || row.Code == "JP") && !slices.Equal(row.Sessions, sessions) {
			t.Fatalf("lost hours: %+v", row)
		}
	}
}

func TestCustomClose(t *testing.T) {
	s, conn := testService(t)
	ctx := t.Context()
	at := func(h, m int) time.Time { return time.Date(2025, 1, 6, h, m, 0, 0, beijing) }
	if _, err := s.SetTradingHours(ctx, "SH", []model.TradingSession{{Open: "10:05", Close: "15:45"}}); err != nil {
		t.Fatal(err)
	}
	hours, err := s.schedules(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		when time.Time
		want bool
	}{
		{at(10, 4), false}, {at(10, 5), true}, {at(16, 15), true}, {at(16, 16), false},
	} {
		if hours[testExchangeID(t, conn, "SH")].sessionActive(tc.when) != tc.want {
			t.Errorf("unexpected sync at %v", tc.when)
		}
	}
	if !hours[testExchangeID(t, conn, "SZ")].sessionActive(at(10, 4)) {
		t.Fatal("SH settings changed SZ")
	}
	now := at(15, 47)
	minutes := dao.NewMinuteKLineDao(conn, KLineAggregator{now: func() time.Time { return now }})
	save := func(symbol string) {
		t.Helper()
		if err := minutes.SaveMinutes(ctx, []model.MinuteKLine{{StockID: testStock(t, conn, symbol).ID, OpenTime: at(10, 30), Close: "10", Source: "tencent", Volume: 3}}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want int64) {
		t.Helper()
		var count int64
		if err := conn.Model(&model.DayKLine{}).Count(&count).Error; err != nil || count != want {
			t.Fatalf("got %d days, want %d: %v", count, want, err)
		}
	}
	var last settlement
	save("SH.600519")
	if err := s.settleKLines(ctx, &last, now); err != nil {
		t.Fatal(err)
	}
	check(0)
	now = at(15, 48)
	if err := s.settleKLines(ctx, &last, now); err != nil {
		t.Fatal(err)
	}
	check(1)
	save("SH.600000")
	check(2)
}
