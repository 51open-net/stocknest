package provider

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
)

// Yahoo fetches US minute bars from the Yahoo Finance chart API.
type Yahoo struct {
	client *http.Client
}

// NewYahoo creates a Yahoo Finance minute-bar provider.
func NewYahoo(client *http.Client) *Yahoo {
	return &Yahoo{client: clientOrDefault(client)}
}

func (p *Yahoo) Name() string { return "yahoo" }

var _ Provider = (*Yahoo)(nil)

type yahooChartResponse struct {
	Chart struct {
		Result []struct {
			Timestamp  []*int64 `json:"timestamp"`
			Indicators struct {
				Quote []struct {
					Open   []*float64 `json:"open"`
					High   []*float64 `json:"high"`
					Low    []*float64 `json:"low"`
					Close  []*float64 `json:"close"`
					Volume []*int64   `json:"volume"`
				} `json:"quote"`
			} `json:"indicators"`
		} `json:"result"`
		Error json.RawMessage `json:"error"`
	} `json:"chart"`
}

func (p *Yahoo) FetchMinutes(ctx context.Context, stock *model.Stock, start, end time.Time, days int) ([]model.MinuteKLine, error) {
	if stock == nil {
		return nil, market.ErrSymbol
	}
	exchange, code, ok := strings.Cut(stock.Symbol, ".")
	if !ok || exchange != "US" || code == "" {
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
	query.Set("period1", strconv.FormatInt(start.Unix(), 10))
	// period2 is exclusive. Include the requested ending minute.
	query.Set("period2", strconv.FormatInt(end.Add(time.Minute).Unix(), 10))
	query.Set("interval", "1m")
	query.Set("events", "history")
	query.Set("includePrePost", "false")
	endpoint := "https://query1.finance.yahoo.com/v8/finance/chart/" + url.PathEscape(code) + "?" + query.Encode()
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
	var payload yahooChartResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&payload); err != nil {
		return nil, market.ErrUnavailable
	}
	if len(payload.Chart.Result) == 0 || len(payload.Chart.Result[0].Indicators.Quote) == 0 {
		return nil, market.ErrUnavailable
	}
	result := payload.Chart.Result[0]
	quote := result.Indicators.Quote[0]
	return parseYahooMinutes(stock.ID, result.Timestamp, quote.Open, quote.High, quote.Low, quote.Close, quote.Volume, start, end)
}

func parseYahooMinutes(stockID int64, timestamps []*int64, opens, highs, lows, closes []*float64, volumes []*int64, start, end time.Time) ([]model.MinuteKLine, error) {
	var rows []model.MinuteKLine
	var previous time.Time
	for i, timestamp := range timestamps {
		if timestamp == nil || i >= len(closes) || i >= len(volumes) || closes[i] == nil || volumes[i] == nil {
			continue
		}
		at := time.Unix(*timestamp, 0).UTC()
		if at.Before(start) || at.After(end) {
			continue
		}
		if !previous.IsZero() && !previous.Before(at) {
			return nil, market.ErrUnavailable
		}
		if !validYahooPrice(*closes[i]) || *volumes[i] < 0 {
			return nil, market.ErrUnavailable
		}
		row := model.MinuteKLine{
			StockID:  stockID,
			OpenTime: at,
			Close:    yahooNumber(*closes[i]),
			Volume:   *volumes[i],
			Source:   "yahoo",
		}
		if i < len(opens) && opens[i] != nil {
			if !validYahooPrice(*opens[i]) {
				return nil, market.ErrUnavailable
			}
			value := yahooNumber(*opens[i])
			row.Open = &value
		}
		if i < len(highs) && highs[i] != nil {
			if !validYahooPrice(*highs[i]) {
				return nil, market.ErrUnavailable
			}
			value := yahooNumber(*highs[i])
			row.High = &value
		}
		if i < len(lows) && lows[i] != nil {
			if !validYahooPrice(*lows[i]) {
				return nil, market.ErrUnavailable
			}
			value := yahooNumber(*lows[i])
			row.Low = &value
		}
		rows = append(rows, row)
		previous = at
	}
	if len(rows) == 0 {
		return nil, market.ErrUnavailable
	}
	return rows, nil
}

func validYahooPrice(value float64) bool {
	return value >= 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}

func yahooNumber(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}
