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
