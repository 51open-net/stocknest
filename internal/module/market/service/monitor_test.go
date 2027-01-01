package service

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
)

func TestTaskRunPagination(t *testing.T) {
	s, conn := testService(t)
	rows := make([]model.TaskRun, 40)
	for i := range rows {
		rows[i] = model.TaskRun{Task: "minutes", Started: time.Unix(1800000000, 0)}
	}
	if err := conn.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		page, size    int
		length, first int
	}{
		{0, 0, 40, 39},
		{2, 10, 10, 29},
		{2, 20, 20, 19},
		{3, 20, 0, 0},
		{1, 50, 40, 39},
	} {
		q := &model.ListTaskRunsRequest{Task: "minutes", Page: tc.page, PageSize: tc.size, Count: true}
		runs, total, err := s.ListTaskRuns(t.Context(), q)
		if err != nil || total != 40 || len(runs) != tc.length {
			t.Fatalf("%+v: got %d of %d, err %v", q, len(runs), total, err)
		}
		if len(runs) > 0 && runs[0].ID != rows[tc.first].ID {
			t.Fatalf("%+v: first ID %d, want %d", q, runs[0].ID, rows[tc.first].ID)
		}
	}
}

func TestMonitorRecords(t *testing.T) {
	s, conn := testService(t)
	ctx := t.Context()
	var exchange model.Exchange
	if err := conn.Where("code = ?", "SH").First(&exchange).Error; err != nil {
		t.Fatal(err)
	}
	stock := model.Stock{ExchangeID: exchange.ID, Symbol: "SH.600519", Name: "测试", Currency: "CNY"}
	if err := conn.Create(&stock).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().Truncate(time.Minute)
	if err := conn.Create(&model.MinuteKLine{StockID: stock.ID, OpenTime: now, Close: "10"}).Error; err != nil {
		t.Fatal(err)
	}
	for j, m := range []market.MinuteResult{
		{Symbol: stock.Symbol, Source: "tencent", Count: 1, FallbackReason: "超时", First: now, Last: now},
		{Symbol: stock.Symbol, Err: errors.New("private")},
		{Symbol: stock.Symbol, Count: 1, First: now, Last: now},
	} {
		at := now.Add(time.Duration(j-3) * time.Minute).Add(123 * time.Millisecond)
		task, trigger := "minutes", "timer"
		if j == 2 {
			task = "settlement"
		}
		run := s.begin(ctx, task, trigger, 1, at)
		run.Total = 1
		run.add(at, m)
		run.end(ctx)
	}
	runs, total, err := s.ListTaskRuns(ctx, &model.ListTaskRunsRequest{Task: "minutes", Symbol: stock.Symbol, Status: "success", Count: true})
	if err != nil || len(runs) != 1 || total != 1 {
		t.Fatalf("runs %v total %d %v", runs, total, err)
	}
	_, items, err := s.GetTaskRun(ctx, runs[0].ID)
	if err != nil || len(items) != 1 || items[0].Status != "fallback_success" || items[0].Fallback == "" {
		t.Fatalf("items %v %v", items, err)
	}
	rows, _, err := s.StockStatus(ctx, &model.ListStockCollectionStatusRequest{})
	if err != nil || len(rows) != 1 || !rows[0].CollectionEnabled || rows[0].Status == "disabled" || rows[0].Failures != 1 || rows[0].Latest != now.UnixMilli() ||
		rows[0].Success != now.Add(-3*time.Minute).UnixMilli()+123 || rows[0].Attempt != now.Add(-2*time.Minute).UnixMilli()+123 {
		t.Fatalf("stats %+v %v", rows, err)
	}
	if _, err := s.SetStockCollection(ctx, stock.Symbol, false); err != nil {
		t.Fatal(err)
	}
	if other, _, err := s.StockStatus(ctx, &model.ListStockCollectionStatusRequest{}); err != nil || len(other) != 1 || other[0].Status != "disabled" || other[0].Latest != now.UnixMilli() {
		t.Fatalf("other %v %v", other, err)
	}
	orphan := &model.TaskRun{Status: "running", Started: now.Add(-5 * time.Minute), Instance: "dead"}
	if err := conn.Create(orphan).Error; err != nil {
		t.Fatal(err)
	}
	cleanup := now.Add(15*24*time.Hour + 456*time.Millisecond)
	if err := s.runs.Maintain(ctx, cleanup.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	r, items, err := s.GetTaskRun(ctx, runs[0].ID)
	if err != nil || len(items) != 0 || r.Status != "success" {
		t.Fatalf("retention %v %v %v", r, items, err)
	}
	if r, _, err := s.GetTaskRun(ctx, orphan.ID); err != nil || r.Status != "interrupted" || !r.Finished.Equal(cleanup) {
		t.Fatal(r, err)
	}
}

func TestMonitorTimeline(t *testing.T) {
	now := time.Date(2026, 12, 28, 10, 30, 0, 0, beijing)
	at := now.Add(-10 * time.Second)
	state := &model.TaskState{Instance: "a", Enabled: true, Boot: at.Add(-3 * time.Minute), Heartbeat: at}
	runs := []*model.TaskRun{{Instance: "a", Task: "minutes", TriggerType: "timer", Scheduled: at.Add(-2 * time.Minute), Started: at.Add(-2 * time.Minute), Status: "success", Succeeded: 2}, {Instance: "a", Task: "minutes", TriggerType: "timer", Scheduled: at, Started: at, Status: "skipped"}}
	o := overview(now, []*model.TaskState{state}, runs)
	line := o.Schedules[0]
	if o.Today != 2 || o.Missed != 1 || o.Success != 2 || len(line.Timeline) != 60 || line.Timeline[58].Status != "missed" || line.Timeline[59].Status != "skipped" {
		t.Fatalf("overview %+v", o)
	}
	state.Enabled = false
	if o := overview(now, []*model.TaskState{state}, nil); o.Missed != 0 || o.Schedules[0].Status != "disabled" {
		t.Fatal(o)
	}
}

func TestMonitorFreshness(t *testing.T) {
	h := schedule{zone: beijing, sessions: []session{{570, 690}, {780, 900}}}
	for _, tc := range []struct {
		hour, min int
		want      string
	}{{9, 32, "normal"}, {9, 34, "delayed"}, {9, 36, "stale"}, {11, 45, "closed"}, {13, 1, "pending"}, {15, 15, "closed"}} {
		now := time.Date(2026, 12, 28, tc.hour, tc.min, 0, 0, beijing)
		got := h.freshness(now, market.StockStatus{Latest: h.at(now, 570).UnixMilli()}, 3, 5)
		if got != tc.want {
			t.Errorf("%v %s", tc, got)
		}
	}
}

func TestStockStatusOrder(t *testing.T) {
	rows := []market.StockStatus{
		{Symbol: "US.AAPL", Status: "stale", Attempt: 30, Success: 30, Latest: 30, Failures: 2},
		{Symbol: "HK.00700", Status: "normal", Attempt: 10, Success: 10, Latest: 10},
		{Symbol: "SH.600519", Status: "failed", Attempt: 20, Success: 20, Latest: 20, Failures: 5},
		{Symbol: "SZ.000001", Status: "failed", Attempt: 20, Success: 20, Latest: 20, Failures: 5},
	}
	for _, tc := range []struct {
		name, sortBy string
		want         []string
	}{
		{"default", "", []string{"HK.00700", "SH.600519", "SZ.000001", "US.AAPL"}},
		{"status", "status", []string{"HK.00700", "SH.600519", "SZ.000001", "US.AAPL"}},
		{"status desc", "-status", []string{"US.AAPL", "SH.600519", "SZ.000001", "HK.00700"}},
		{"symbol", "symbol", []string{"HK.00700", "SH.600519", "SZ.000001", "US.AAPL"}},
		{"attempt", "attempt", []string{"HK.00700", "SH.600519", "SZ.000001", "US.AAPL"}},
		{"success desc", "-success", []string{"US.AAPL", "SH.600519", "SZ.000001", "HK.00700"}},
		{"latest", "latest", []string{"HK.00700", "SH.600519", "SZ.000001", "US.AAPL"}},
		{"failures desc", "-failures", []string{"SH.600519", "SZ.000001", "US.AAPL", "HK.00700"}},
		{"multiple", "failures,-symbol", []string{"HK.00700", "US.AAPL", "SZ.000001", "SH.600519"}},
	} {
		sort, err := market.ParseSort(tc.sortBy, market.StatusSortFields...)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		got := slices.Clone(rows)
		sortStockStatus(got, sort)
		symbols := make([]string, 0, len(got))
		for _, row := range got {
			symbols = append(symbols, row.Symbol)
		}
		if !slices.Equal(symbols, tc.want) {
			t.Fatalf("%s: got %v, want %v", tc.name, symbols, tc.want)
		}
	}
}

func TestStockStatusRejectsUnknownSort(t *testing.T) {
	s, _ := testService(t)
	for _, invalid := range []string{"price", "symbol,-symbol"} {
		if _, _, err := s.StockStatus(t.Context(), &model.ListStockCollectionStatusRequest{SortBy: invalid}); !errors.Is(err, market.ErrSort) {
			t.Fatalf("accepted %q", invalid)
		}
	}
}
