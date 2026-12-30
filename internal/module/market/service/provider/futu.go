package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
)

// Futu fetches minute bars from the Futu web quote API.
type Futu struct {
	client *http.Client
}

// NewFutu creates a Futu minute-bar provider.
func NewFutu(client *http.Client) *Futu {
	return &Futu{client: clientOrDefault(client)}
}

func (p *Futu) Name() string { return "futu" }

var _ Provider = (*Futu)(nil)

type futuKLine struct {
	Time      string          `json:"time"`
	Timestamp json.RawMessage `json:"timestamp"`
	Open      json.RawMessage `json:"open"`
	High      json.RawMessage `json:"high"`
	Low       json.RawMessage `json:"low"`
	Close     json.RawMessage `json:"close"`
	Volume    json.RawMessage `json:"volume"`
}

type futuResponse struct {
	Code int `json:"code"`
	Data struct {
		KLineList []futuKLine `json:"kline_list"`
		Klines    []futuKLine `json:"klines"`
	} `json:"data"`
}

func (p *Futu) FetchMinutes(ctx context.Context, stock *model.Stock, start, end time.Time, days int) ([]model.MinuteKLine, error) {
	if stock == nil {
		return nil, market.ErrSymbol
	}
	marketCode, zone, code, ok := futuMarket(stock.Symbol)
	if !ok {
		return nil, market.ErrUnavailable
	}
	if end.IsZero() {
		end = time.Now()
	}
	if start.IsZero() {
		if days < 1 {
			days = 1
		}
		start = end.Add(-time.Duration(days) * 24 * time.Hour)
	}
	if !start.Before(end) {
		return nil, market.ErrRange
	}

	query := url.Values{}
	query.Set("market", marketCode)
	query.Set("code", code)
	query.Set("kline_type", "K_1M")
	query.Set("begin_time", start.In(zone).Format(time.DateTime))
	query.Set("end_time", end.In(zone).Format(time.DateTime))
	query.Set("limit", "5000")
	endpoint := "https://www.futunn.com/quote-api/quote-v2/stock/kline?" + query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "StockNest/1.0")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, market.ErrUnavailable
	}
	var payload futuResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&payload); err != nil || payload.Code != 0 {
		return nil, market.ErrUnavailable
	}
	lines := payload.Data.KLineList
	if len(lines) == 0 {
		lines = payload.Data.Klines
	}
	return parseFutuMinutes(stock.ID, lines, zone, start, end)
}

func futuMarket(symbol string) (string, *time.Location, string, bool) {
	exchange, code, ok := strings.Cut(symbol, ".")
	if !ok || code == "" {
		return "", nil, "", false
	}
	switch exchange {
	case "US":
		return "us", model.ExchangeZone("USD"), code, true
	case "HK":
		return "hk", model.ExchangeZone("CNY"), code, true
	case "SH":
		return "sh", model.ExchangeZone("CNY"), code, true
	case "SZ":
		return "sz", model.ExchangeZone("CNY"), code, true
	default:
		return "", nil, "", false
	}
}

func parseFutuMinutes(stockID int64, lines []futuKLine, zone *time.Location, start, end time.Time) ([]model.MinuteKLine, error) {
	var rows []model.MinuteKLine
	var previous time.Time
	for _, line := range lines {
		at, err := futuTime(line.Time, line.Timestamp, zone)
		if err != nil {
			return nil, market.ErrUnavailable
		}
		if at.Before(start) || at.After(end) {
			continue
		}
		if !previous.IsZero() && !previous.Before(at) {
			return nil, market.ErrUnavailable
		}
		open, ok := futuDecimal(line.Open)
		if !ok {
			return nil, market.ErrUnavailable
		}
		high, ok := futuDecimal(line.High)
		if !ok {
			return nil, market.ErrUnavailable
		}
		low, ok := futuDecimal(line.Low)
		if !ok {
			return nil, market.ErrUnavailable
		}
		close, ok := futuDecimal(line.Close)
		if !ok || strings.Trim(close, "0.") == "" {
			return nil, market.ErrUnavailable
		}
		volume, ok := futuVolume(line.Volume)
		if !ok {
			return nil, market.ErrUnavailable
		}
		rows = append(rows, model.MinuteKLine{
			StockID: stockID, OpenTime: at.UTC(), Source: "futu", Close: close, Volume: volume,
			Open: &open, High: &high, Low: &low,
		})
		previous = at
	}
	if len(rows) == 0 {
		return nil, market.ErrUnavailable
	}
	return rows, nil
}

func futuTime(value string, timestamp json.RawMessage, zone *time.Location) (time.Time, error) {
	if len(timestamp) > 0 && string(timestamp) != "null" {
		seconds, err := strconv.ParseInt(strings.Trim(string(timestamp), `" `), 10, 64)
		if err != nil {
			return time.Time{}, err
		}
		if seconds > 1e11 || seconds < -1e11 {
			seconds /= 1000
		}
		return time.Unix(seconds, 0).UTC(), nil
	}
	for _, layout := range []string{time.RFC3339, time.DateTime, "2006-01-02 15:04"} {
		if at, err := time.ParseInLocation(layout, value, zone); err == nil {
			return at, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid futu timestamp %q", value)
}

func futuDecimal(raw json.RawMessage) (string, bool) {
	value := strings.TrimSpace(string(raw))
	if value == "" || value == "null" {
		return "", false
	}
	if strings.HasPrefix(value, `"`) {
		if err := json.Unmarshal(raw, &value); err != nil {
			return "", false
		}
	}
	if !decimalPattern.MatchString(value) {
		return "", false
	}
	return value, true
}

func futuVolume(raw json.RawMessage) (int64, bool) {
	value := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	if value == "" || value == "null" {
		return 0, false
	}
	volume, err := strconv.ParseInt(value, 10, 64)
	if err == nil && volume >= 0 {
		return volume, true
	}
	number, err := strconv.ParseFloat(value, 64)
	if err != nil || number < 0 || number != float64(int64(number)) {
		return 0, false
	}
	return int64(number), true
}
