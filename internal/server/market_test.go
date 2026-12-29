package server

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	"github.com/samber/do/v2"

	"github.com/51open-net/stocknest/internal/config"
	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/internal/module/user"
)

func TestExchangeHTTP(t *testing.T) {
	ctrl := gomock.NewController(t)
	users, markets := user.NewMockService(ctrl), market.NewMockService(ctrl)
	i := do.New()
	defer i.Shutdown()
	do.ProvideValue(i, config.Config{})
	do.ProvideValue[user.Service](i, users)
	do.ProvideValue[market.Service](i, markets)
	handler, err := Route(i, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	session := user.Session{}
	session.User.ID = 7
	e := model.Exchange{Code: "JP", Name: "东京", TimeZone: "Asia/Tokyo", Sessions: []model.TradingSession{{Open: "09:00", Close: "15:30"}}}
	for _, tc := range []struct{ method, body string }{
		{"ListExchanges", "{}"},
		{"AddExchange", `{"code":"JP","name":"东京","timeZone":"Asia/Tokyo","sessions":[{"open":"09:00","close":"15:30"}]}`},
		{"SetTradingHours", `{"code":"JP","sessions":[{"open":"09:00","close":"15:30"}]}`},
	} {
		request := func(auth bool) *httptest.ResponseRecorder {
			r := httptest.NewRequest(http.MethodPost, "/stocknest.market.v1.MarketService/"+tc.method, strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
			if auth {
				r.AddCookie(&http.Cookie{Name: "stocknest_session", Value: "session"})
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			return w
		}
		if w := request(false); w.Code != http.StatusUnauthorized {
			t.Fatalf("anonymous %s: %d", tc.method, w.Code)
		}
		users.EXPECT().Current(gomock.Any(), "session").Return(session, nil)
		switch tc.method {
		case "ListExchanges":
			markets.EXPECT().ListExchanges(gomock.Any()).Return([]*model.Exchange{&e}, nil)
		case "AddExchange":
			markets.EXPECT().AddExchange(gomock.Any(), e).Return(&e, nil)
		case "SetTradingHours":
			markets.EXPECT().SetTradingHours(gomock.Any(), e.Code, e.Sessions).Return(&e, nil)
		}
		w := request(true)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "15:30") || !strings.Contains(w.Body.String(), "Asia/Tokyo") {
			t.Fatalf("%s: %d %s", tc.method, w.Code, w.Body)
		}
	}
}

func TestStockCatalogHTTP(t *testing.T) {
	ctrl := gomock.NewController(t)
	users, markets := user.NewMockService(ctrl), market.NewMockService(ctrl)
	i := do.New()
	defer i.Shutdown()
	do.ProvideValue(i, config.Config{})
	do.ProvideValue[user.Service](i, users)
	do.ProvideValue[market.Service](i, markets)
	handler, err := Route(i, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	session := user.Session{}
	session.User.ID = 7
	stock := &model.Stock{Symbol: "US.AAPL", Name: "Apple", Currency: "USD"}
	for _, method := range []string{"AddStock", "ListStocks"} {
		body := "{}"
		if method == "AddStock" {
			body = `{"symbol":"AAPL"}`
		}
		request := func(auth bool) *httptest.ResponseRecorder {
			r := httptest.NewRequest(http.MethodPost, "/stocknest.market.v1.MarketService/"+method, strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			if auth {
				r.AddCookie(&http.Cookie{Name: "stocknest_session", Value: "session"})
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			return w
		}
		if w := request(false); w.Code != http.StatusUnauthorized {
			t.Fatalf("anonymous %s: %d", method, w.Code)
		}
		users.EXPECT().Current(gomock.Any(), "session").Return(session, nil)
		if method == "AddStock" {
			markets.EXPECT().AddStock(gomock.Any(), "AAPL").Return(stock, nil)
		} else {
			markets.EXPECT().ListStocks(gomock.Any()).Return([]*model.Stock{stock}, nil)
		}
		if w := request(true); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "US.AAPL") {
			t.Fatalf("%s: %d %s", method, w.Code, w.Body)
		}
	}
}

func TestWatchlistResponses(t *testing.T) {
	ctrl := gomock.NewController(t)
	users, markets := user.NewMockService(ctrl), market.NewMockService(ctrl)
	i := do.New()
	defer i.Shutdown()
	do.ProvideValue(i, config.Config{})
	do.ProvideValue[user.Service](i, users)
	do.ProvideValue[market.Service](i, markets)
	handler, err := Route(i, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	session := user.Session{}
	session.User.ID = 7
	const symbol = "US.AAPL"
	for _, method := range []string{"ListWatchlist", "FollowStock", "UnfollowStock", "RefreshQuotes"} {
		t.Run(method, func(t *testing.T) {
			users.EXPECT().Current(gomock.Any(), "session").Return(session, nil)
			body := "{}"
			switch method {
			case "FollowStock":
				body = `{"symbol":"US.AAPL"}`
				markets.EXPECT().Follow(gomock.Any(), int64(7), symbol).Return(nil)
			case "UnfollowStock":
				body = `{"symbol":"US.MSFT"}`
				markets.EXPECT().Unfollow(gomock.Any(), int64(7), "US.MSFT").Return(nil)
			case "RefreshQuotes":
				markets.EXPECT().Refresh(gomock.Any(), int64(7)).Return([]string{symbol}, nil)
			}
			markets.EXPECT().List(gomock.Any(), int64(7)).Return([]model.Quote{{Symbol: symbol, Currency: "USD"}}, nil)
			r := httptest.NewRequest(http.MethodPost, "/stocknest.market.v1.MarketService/"+method, strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			r.AddCookie(&http.Cookie{Name: "stocknest_session", Value: "session"})
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			var got struct {
				Quotes        []struct{ Symbol string } `json:"quotes"`
				FailedSymbols []string                  `json:"failedSymbols"`
			}
			if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Quotes) != 1 || got.Quotes[0].Symbol != symbol {
				t.Fatalf("unexpected response: %d %s", w.Code, w.Body)
			}
			if method == "RefreshQuotes" && (len(got.FailedSymbols) != 1 || got.FailedSymbols[0] != symbol) {
				t.Fatalf("missing failed symbols: %s", w.Body)
			}
		})
	}
}

func TestGetMinutesHTTP(t *testing.T) {
	ctrl := gomock.NewController(t)
	users := user.NewMockService(ctrl)
	markets := market.NewMockService(ctrl)
	i := do.New()
	defer i.Shutdown()
	do.ProvideValue(i, config.Config{})
	do.ProvideValue[user.Service](i, users)
	do.ProvideValue[market.Service](i, markets)
	handler, err := Route(i, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	request := func(cookie string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/stocknest.market.v1.MarketService/GetMinutes",
			strings.NewReader(`{"symbol":"US.AAPL","date":"2025-07-07"}`))
		r.Header.Set("Content-Type", "application/json")
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: "stocknest_session", Value: cookie})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	if w := request(""); w.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous request: %d %s", w.Code, w.Body)
	}
	session := user.Session{}
	session.User.ID = 7
	users.EXPECT().Current(gomock.Any(), "session").Return(session, nil).Times(2)
	markets.EXPECT().GetMinutes(gomock.Any(), int64(7), "US.AAPL", "2025-07-07").Return(nil, market.ErrSymbol)
	if w := request("session"); w.Code != http.StatusBadRequest {
		t.Fatalf("unwatched symbol: %d %s", w.Code, w.Body)
	}
	rows := []model.MinuteKLine{{ID: 1, OpenTime: time.Date(2025, 7, 7, 13, 30, 0, 0, time.UTC), Close: "120.01", Volume: 25, Source: "tencent"}}
	markets.EXPECT().GetMinutes(gomock.Any(), int64(7), "US.AAPL", "2025-07-07").Return(rows, nil)
	w := request("session")
	var out struct {
		Minutes []struct{ OpenTime, Close, Volume, Source string }
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &out) != nil || len(out.Minutes) != 1 {
		t.Fatalf("response: %d %s", w.Code, w.Body)
	}
	if got := out.Minutes[0]; got.OpenTime != "2025-07-07T13:30:00Z" || got.Close != "120.01" || got.Volume != "25" || got.Source != "tencent" {
		t.Fatalf("minute = %+v", got)
	}
}
