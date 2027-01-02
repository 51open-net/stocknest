package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
)

// Eastmoney fetches minute bars from the Eastmoney trends API.
type Eastmoney struct {
	client *http.Client
	base
}

// NewEastmoney creates an Eastmoney minute-bar provider.
func NewEastmoney(client *http.Client, logger *slog.Logger) *Eastmoney {
	return &Eastmoney{client: clientOrDefault(client), base: base{logger: providerLogger(logger, "eastmoney"), name: "eastmoney"}}
}

func (p *Eastmoney) Name() string { return "eastmoney" }

var _ Provider = (*Eastmoney)(nil)

type trendResponse struct {
	RC   int `json:"rc"`
	Data *struct {
		Code   string   `json:"code"`
		Market int      `json:"market"`
		Trends []string `json:"trends"`
	} `json:"data"`
}

func (p *Eastmoney) FetchMinutes(ctx context.Context, stock *model.Stock, start, end time.Time, days int) ([]model.MinuteKLine, error) {
	symbol := stock.Symbol
	exchange, code, ok := strings.Cut(symbol, ".")
	if !ok {
		return nil, market.ErrSymbol
	}
	ids := map[string][]int{"SH": {1}, "SZ": {0}, "HK": {116}, "US": {105, 106, 107}}[exchange]
	// US tickers may be listed on Nasdaq, NYSE or AMEX.
	for _, id := range ids {
		endpoint := fmt.Sprintf("https://push2his.eastmoney.com/api/qt/stock/trends2/get?fields1=f1,f2,f3,f4,f5,f6,f7,f8,f9,f10,f11,f12,f13&fields2=f51,f52,f53,f54,f55,f56,f57,f58&iscr=0&ndays=%d&secid=%d.%s", days, id, code)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, p.failure(ctx, symbol, "request", fmt.Errorf("create request: %w", err))
		}
		resp, err := p.client.Do(req)
		if err != nil {
			return nil, p.failure(ctx, symbol, "request", fmt.Errorf("request minute data: %w", err))
		}
		var payload trendResponse
		err = json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&payload)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, p.failure(ctx, symbol, "response", fmt.Errorf("minute HTTP status %d", resp.StatusCode))
		}
		if err != nil {
			return nil, p.failure(ctx, symbol, "decode", fmt.Errorf("decode minute data: %w", err))
		}
		data := payload.Data
		if data == nil {
			continue
		}
		if payload.RC != 0 || data.Code != code || data.Market != id {
			return nil, p.failure(ctx, symbol, "response", fmt.Errorf("the response held code %q in market %d with rc %d", data.Code, data.Market, payload.RC))
		}
		return p.parseMinutes(ctx, symbol, stock.ID, data.Trends, start, end)
	}
	return nil, p.skip(symbol, fmt.Errorf("no market of %s holds the symbol", exchange))
}

// Eastmoney timestamps are in Beijing time, including US sessions.
func (p *Eastmoney) parseMinutes(ctx context.Context, symbol string, stockID int64, lines []string, start, end time.Time) ([]model.MinuteKLine, error) {
	var rows []model.MinuteKLine
	for _, line := range lines {
		fields := strings.Split(line, ",")
		if len(fields) < 6 {
			return nil, p.failure(ctx, symbol, "parse", fmt.Errorf("the line held %d fields", len(fields)))
		}
		at, err := time.ParseInLocation("2006-01-02 15:04", fields[0], model.ExchangeZone("CNY"))
		if err != nil {
			return nil, p.failure(ctx, symbol, "parse", fmt.Errorf("the line held an invalid time %q", fields[0]))
		}
		if at.Before(start) || at.After(end) {
			continue
		}
		for _, price := range fields[1:5] {
			if !decimalPattern.MatchString(price) {
				return nil, p.failure(ctx, symbol, "parse", fmt.Errorf("the line held an invalid price %q", price))
			}
		}
		n, err := strconv.ParseInt(fields[5], 10, 64)
		if err != nil {
			return nil, p.failure(ctx, symbol, "parse", fmt.Errorf("the line held an invalid volume %q", fields[5]))
		}
		if n < 0 {
			return nil, p.failure(ctx, symbol, "parse", fmt.Errorf("the line held a negative volume %d", n))
		}
		if strings.Trim(fields[2], "0.") == "" {
			return nil, p.failure(ctx, symbol, "parse", fmt.Errorf("the line held no close price"))
		}
		row := model.MinuteKLine{StockID: stockID, OpenTime: at.UTC(), Close: fields[2], High: &fields[3], Low: &fields[4], Volume: n, Source: "eastmoney"}
		if strings.Trim(fields[1], "0.") != "" {
			row.Open = &fields[1]
		}
		if len(rows) > 0 && !rows[len(rows)-1].OpenTime.Before(at) {
			return nil, p.failure(ctx, symbol, "parse", fmt.Errorf("the lines were not in time order at %s", at.Format(time.RFC3339)))
		}
		rows = append(rows, row)
	}
	return rows, nil
}
