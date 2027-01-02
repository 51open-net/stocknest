package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/51open-net/stocknest/internal/module/market/model"
)

var decimalPattern = regexp.MustCompile(`^[0-9]{1,16}(\.[0-9]{1,6})?$`)

// Tencent fetches minute bars from the Tencent appstock API.
type Tencent struct {
	client *http.Client
	base
}

// NewTencent creates a Tencent minute-bar provider.
func NewTencent(client *http.Client, logger *slog.Logger) *Tencent {
	return &Tencent{client: clientOrDefault(client), base: base{logger: providerLogger(logger, "tencent"), name: "tencent"}}
}

func (p *Tencent) Name() string { return "tencent" }

var _ Provider = (*Tencent)(nil)

type minuteDay struct {
	Date   string   `json:"date"`
	Points []string `json:"data"`
}

func (p *Tencent) FetchMinutes(ctx context.Context, stock *model.Stock, start, end time.Time, days int) ([]model.MinuteKLine, error) {
	symbol := stock.Symbol
	key := strings.ToLower(symbol[:2]) + symbol[3:]
	endpoint := "day"
	zone := model.ExchangeZone("CNY")
	if days == 1 {
		endpoint = "minute"
	}
	if strings.HasPrefix(symbol, "US.") {
		endpoint = "UsMinute"
		zone = model.ExchangeZone("USD")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://web.ifzq.gtimg.cn/appstock/app/"+endpoint+"/query?code="+key, nil)
	if err != nil {
		return nil, p.failure(ctx, symbol, "request", fmt.Errorf("create request: %w", err))
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, p.failure(ctx, symbol, "request", fmt.Errorf("request minute data: %w", err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, p.failure(ctx, symbol, "response", fmt.Errorf("minute HTTP status %d", resp.StatusCode))
	}
	var payload struct {
		Code int `json:"code"`
		Data map[string]struct {
			Data json.RawMessage `json:"data"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&payload); err != nil {
		return nil, p.failure(ctx, symbol, "decode", fmt.Errorf("decode minute data: %w", err))
	}
	if payload.Code != 0 {
		return nil, p.failure(ctx, symbol, "response", fmt.Errorf("minute provider code %d", payload.Code))
	}
	raw := payload.Data[key].Data
	var sessions []minuteDay
	if endpoint == "day" {
		if err := json.Unmarshal(raw, &sessions); err != nil {
			return nil, p.failure(ctx, symbol, "decode", fmt.Errorf("decode day data: %w", err))
		}
		slicesReverse(sessions)
	} else {
		var session minuteDay
		if err := json.Unmarshal(raw, &session); err != nil {
			return nil, p.failure(ctx, symbol, "decode", fmt.Errorf("decode minute data: %w", err))
		}
		sessions = []minuteDay{session}
	}
	if len(sessions) == 0 {
		return nil, p.skip(symbol, fmt.Errorf("the response held no session"))
	}
	var rows []model.MinuteKLine
	for _, day := range sessions {
		var prior int64
		for _, point := range day.Points {
			fields := strings.Fields(point)
			if len(fields) < 3 {
				return nil, p.failure(ctx, symbol, "parse", fmt.Errorf("the point held %d fields", len(fields)))
			}
			if !decimalPattern.MatchString(fields[1]) {
				return nil, p.failure(ctx, symbol, "parse", fmt.Errorf("the point held an invalid price %q", fields[1]))
			}
			at, err := time.ParseInLocation("200601021504", day.Date+fields[0], zone)
			if err != nil {
				return nil, p.failure(ctx, symbol, "parse", fmt.Errorf("the point held an invalid time %q", day.Date+fields[0]))
			}
			total, err := strconv.ParseInt(fields[2], 10, 64)
			if err != nil {
				return nil, p.failure(ctx, symbol, "parse", fmt.Errorf("the point held an invalid volume %q", fields[2]))
			}
			if total < prior {
				return nil, p.failure(ctx, symbol, "parse", fmt.Errorf("the point volume %d fell below %d", total, prior))
			}
			// Compute the delta before filtering so the first selected minute is accurate.
			n := total - prior
			prior = total
			if at.Before(start) || at.After(end) || strings.Trim(fields[1], "0.") == "" {
				continue
			}
			if len(rows) > 0 && !rows[len(rows)-1].OpenTime.Before(at) {
				return nil, p.failure(ctx, symbol, "parse", fmt.Errorf("the points were not in time order at %s", at.Format(time.RFC3339)))
			}
			rows = append(rows, model.MinuteKLine{StockID: stock.ID, OpenTime: at.UTC(), Close: fields[1], Volume: n, Source: "tencent"})
		}
	}
	return rows, nil
}

func slicesReverse[T any](values []T) {
	for left, right := 0, len(values)-1; left < right; left, right = left+1, right-1 {
		values[left], values[right] = values[right], values[left]
	}
}
