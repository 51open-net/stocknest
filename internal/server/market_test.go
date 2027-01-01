package server

import (
	"bytes"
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
	usermodel "github.com/51open-net/stocknest/internal/module/user/model"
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
	session := user.Session{User: &usermodel.User{ID: 7}}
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
			markets.EXPECT().ListExchanges(gomock.Any(), &model.ListExchangesRequest{}).Return([]*model.Exchange{&e}, 0, nil)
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
	session := user.Session{User: &usermodel.User{ID: 7}}
	stock := &model.Stock{Symbol: "US.AAPL", Name: "Apple", Currency: "USD"}
	for _, method := range []string{"SearchStocks", "PreviewStock", "AddStock", "DeleteStock", "ListStocks", "SetStockCollection"} {
		body := "{}"
		if method == "SearchStocks" {
			body = `{"name":"苹果"}`
		} else if method == "PreviewStock" || method == "AddStock" || method == "DeleteStock" {
			body = `{"symbol":"AAPL"}`
		} else if method == "SetStockCollection" {
			body = `{"symbol":"US.AAPL","enabled":false}`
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
		switch method {
		case "SearchStocks":
			markets.EXPECT().SearchStocks(gomock.Any(), "苹果").Return([]market.StockMatch{{Symbol: stock.Symbol, Name: "苹果"}}, nil)
		case "PreviewStock":
			markets.EXPECT().PreviewStock(gomock.Any(), "AAPL").Return(stock, nil)
		case "AddStock":
			markets.EXPECT().AddStock(gomock.Any(), "AAPL").Return(stock, nil)
		case "DeleteStock":
			markets.EXPECT().DeleteStock(gomock.Any(), "AAPL").Return(nil)
		case "SetStockCollection":
			markets.EXPECT().SetStockCollection(gomock.Any(), stock.Symbol, false).Return(stock, nil)
		case "ListStocks":
			markets.EXPECT().ListStocks(gomock.Any(), &model.ListStocksRequest{}).Return([]*model.Stock{stock}, 0, nil)
		}
		if w := request(true); w.Code != http.StatusOK || (method != "DeleteStock" && !strings.Contains(w.Body.String(), "US.AAPL")) {
			t.Fatalf("%s: %d %s", method, w.Code, w.Body)
		}
	}
}

func TestQuoteResponses(t *testing.T) {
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
	session := user.Session{User: &usermodel.User{ID: 7}}
	const symbol = "US.AAPL"
	users.EXPECT().Current(gomock.Any(), "session").Return(session, nil)
	markets.EXPECT().ListQuotes(gomock.Any(), &model.ListQuotesRequest{}).Return([]*model.Quote{{Symbol: symbol, Currency: "USD"}}, 0, nil)
	r := httptest.NewRequest(http.MethodPost, "/stocknest.market.v1.MarketService/ListQuotes", strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: "stocknest_session", Value: "session"})
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	var got struct {
		Quotes []struct{ Symbol string } `json:"quotes"`
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Quotes) != 1 || got.Quotes[0].Symbol != symbol {
		t.Fatalf("unexpected response: %d %s", w.Code, w.Body)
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
	session := user.Session{User: &usermodel.User{ID: 7}}
	users.EXPECT().Current(gomock.Any(), "session").Return(session, nil).Times(2)
	markets.EXPECT().GetMinutes(gomock.Any(), "US.AAPL", "2025-07-07").Return(nil, market.ErrSymbol)
	if w := request("session"); w.Code != http.StatusBadRequest {
		t.Fatalf("unknown symbol: %d %s", w.Code, w.Body)
	}
	rows := []*model.MinuteKLine{{ID: 1, OpenTime: time.Date(2025, 7, 7, 13, 30, 0, 0, time.UTC), Close: "120.01", Volume: 25, Source: "tencent"}}
	markets.EXPECT().GetMinutes(gomock.Any(), "US.AAPL", "2025-07-07").Return(rows, nil)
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

func TestPullMinutesHTTP(t *testing.T) {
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
	request := func(cookie, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/stocknest.market.v1.MarketService/PullMinutes", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: "stocknest_session", Value: cookie})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	if w := request("", `{"symbol":"SH.600519","start":"2025-01-06T01:30:00Z","end":"2025-01-06T01:31:00Z"}`); w.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous request: %d %s", w.Code, w.Body)
	}
	session := user.Session{User: &usermodel.User{ID: 7}}
	users.EXPECT().Current(gomock.Any(), "session").Return(session, nil)
	markets.EXPECT().PullMinutes(gomock.Any(), int64(7), "SH.600519", gomock.Any(), gomock.Any()).Return([]market.MinuteResult{{
		Symbol: "SH.600519", Count: 2, First: time.Date(2025, 1, 6, 1, 30, 0, 0, time.UTC), Last: time.Date(2025, 1, 6, 1, 31, 0, 0, time.UTC), Source: "eastmoney",
	}}, nil)
	w := request("session", `{"symbol":"SH.600519","start":"2025-01-06T01:30:00Z","end":"2025-01-06T01:31:00Z"}`)
	var out struct {
		Results []struct {
			Symbol, First, Last, Source string
			Count                       int
		}
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &out) != nil || len(out.Results) != 1 {
		t.Fatalf("response: %d %s", w.Code, w.Body)
	}
	if got := out.Results[0]; got.Symbol != "SH.600519" || got.Count != 2 || got.Source != "eastmoney" || got.First != "2025-01-06T01:30:00Z" || got.Last != "2025-01-06T01:31:00Z" {
		t.Fatalf("result = %+v", got)
	}
	users.EXPECT().Current(gomock.Any(), "session").Return(session, nil)
	markets.EXPECT().PullMinutes(gomock.Any(), int64(7), "SH.600519,US.AAPL", gomock.Any(), gomock.Any()).Return([]market.MinuteResult{{Symbol: "SH.600519"}, {Symbol: "US.AAPL"}}, nil)
	w = request("session", `{"symbols":["SH.600519","US.AAPL"],"start":"2025-01-06T01:30:00Z","end":"2025-01-06T01:31:00Z"}`)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"symbol":"US.AAPL"`) {
		t.Fatalf("multiple response: %d %s", w.Code, w.Body)
	}
}

func TestListStocksSortHTTP(t *testing.T) {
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
	session := user.Session{User: &usermodel.User{ID: 7}}
	users.EXPECT().Current(gomock.Any(), "session").Return(session, nil)
	markets.EXPECT().ListStocks(gomock.Any(), &model.ListStocksRequest{SortBy: "collection,-market"}).Return(nil, 0, nil)
	r := httptest.NewRequest(http.MethodPost, "/stocknest.market.v1.MarketService/ListStocks", strings.NewReader(`{"sortBy":"collection,-market"}`))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: "stocknest_session", Value: "session"})
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("sorted list: %d %s", w.Code, w.Body)
	}
}

func TestRequestLogLinksTheRequestToTheAccount(t *testing.T) {
	ctrl := gomock.NewController(t)
	users, markets := user.NewMockService(ctrl), market.NewMockService(ctrl)
	i := do.New()
	defer i.Shutdown()
	do.ProvideValue(i, config.Config{})
	do.ProvideValue[user.Service](i, users)
	do.ProvideValue[market.Service](i, markets)
	var logs bytes.Buffer
	handler, err := Route(i, slog.New(slog.NewJSONHandler(&logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	users.EXPECT().Current(gomock.Any(), "session").Return(user.Session{User: &usermodel.User{ID: 7}}, nil)
	markets.EXPECT().ListExchanges(gomock.Any(), &model.ListExchangesRequest{}).Return([]*model.Exchange{}, 0, nil)

	request := httptest.NewRequest(http.MethodPost, "/stocknest.market.v1.MarketService/ListExchanges", strings.NewReader("{}"))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: "stocknest_session", Value: "session"})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", response.Code, response.Body.String())
	}
	id := response.Header().Get("X-Request-Id")
	if id == "" {
		t.Fatal("the response carries no request identifier")
	}
	record := logs.String()
	for _, want := range []string{`"request_id":"` + id + `"`, `"user_id":7`, `"status":200`, `"duration_ms"`} {
		if !strings.Contains(record, want) {
			t.Fatalf("logs miss %q: %s", want, record)
		}
	}
}
