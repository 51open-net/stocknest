package server

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/golang/mock/gomock"
	"github.com/samber/do/v2"

	"github.com/51open-net/stocknest/internal/config"
	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/user"
)

func TestMonitorPermissions(t *testing.T) {
	ctrl := gomock.NewController(t)
	users, markets := user.NewMockService(ctrl), market.NewMockService(ctrl)
	i := do.New()
	defer i.Shutdown()
	do.ProvideValue(i, config.Config{Market: config.Market{MonitorAdmins: []string{"ops"}}})
	do.ProvideValue[user.Service](i, users)
	do.ProvideValue[market.Service](i, markets)
	h, err := Route(i, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	check := func(name, method string, want int) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "/stocknest.market.v1.MarketService/"+method, strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
		if name != "" {
			session := user.Session{}
			session.User.ID = 7
			session.User.Username = name
			users.EXPECT().Current(gomock.Any(), "session").Return(session, nil)
			r.AddCookie(&http.Cookie{Name: "stocknest_session", Value: "session"})
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", name, method, w.Code, w.Body)
		}
	}
	for _, method := range []string{"GetCollectionOverview", "ListTaskRuns", "GetTaskRun", "ListStockCollectionStatus"} {
		check("", method, 401)
		if method != "ListStockCollectionStatus" {
			check("reader", method, 403)
		}
	}
	markets.EXPECT().StockStatus(gomock.Any(), int64(7), false)
	check("reader", "ListStockCollectionStatus", 200)
	markets.EXPECT().StockStatus(gomock.Any(), int64(7), true)
	check("ops", "ListStockCollectionStatus", 200)
	markets.EXPECT().CollectionOverview(gomock.Any())
	check("ops", "GetCollectionOverview", 200)
}
