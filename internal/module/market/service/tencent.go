package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"

	"github.com/51open-net/stocknest/internal/logging"
	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
)

var (
	mainland = regexp.MustCompile(`^[036][0-9]{5}$`)
	hongKong = regexp.MustCompile(`^[0-9]{5}$`)
	us       = regexp.MustCompile(`^[A-Z]{1,6}$`)
	decimal  = regexp.MustCompile(`^[0-9]{1,16}(\.[0-9]{1,6})?$`)
	volume   = regexp.MustCompile(`^[0-9]+(\.0+)?$`)
)

// Normalize both bare tickers and the canonical symbols returned by the API.
func normalize(input string) (string, error) {
	input = strings.ToUpper(strings.TrimSpace(input))
	prefix, code, qualified := strings.Cut(input, ".")
	if !qualified {
		code = input
	}
	var exchange string
	switch {
	case mainland.MatchString(code):
		exchange = "SZ"
		if code[0] == '6' {
			exchange = "SH"
		}
	case hongKong.MatchString(code):
		exchange = "HK"
	case us.MatchString(code):
		exchange = "US"
	default:
		return "", market.ErrSymbol
	}
	if qualified && prefix != exchange {
		return "", market.ErrSymbol
	}
	return exchange + "." + code, nil
}

func (s *Service) fetch(ctx context.Context, symbols []string) (map[string]model.Quote, error) {
	keys := make([]string, 0, len(symbols))
	requested := make(map[string]string, len(symbols))
	for _, symbol := range symbols {
		key := strings.ToLower(symbol[:2]) + symbol[3:]
		keys = append(keys, key)
		requested["v_"+key] = symbol
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://qt.gtimg.cn/q="+strings.Join(keys, ","), nil)
	if err != nil {
		return nil, logging.Error(ctx, s.log(ctx), "create quote request failed", err, "symbols", len(symbols))
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, logging.Error(ctx, s.log(ctx), "fetch quotes failed", fmt.Errorf("fetch quotes: %w", err), "symbols", len(symbols))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, logging.Error(ctx, s.log(ctx), "quote request rejected", fmt.Errorf("quote HTTP status %d", resp.StatusCode), "status", resp.StatusCode, "symbols", len(symbols))
	}
	const limit = 1 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, logging.Error(ctx, s.log(ctx), "read quotes failed", fmt.Errorf("read quotes: %w", err), "symbols", len(symbols))
	}
	if len(body) > limit {
		return nil, logging.Error(ctx, s.log(ctx), "quote response too large", errors.New("quote response too large"), "symbols", len(symbols))
	}
	decoded, err := simplifiedchinese.GBK.NewDecoder().Bytes(body)
	if err != nil {
		return nil, logging.Error(ctx, s.log(ctx), "decode quotes failed", fmt.Errorf("decode quotes: %w", err), "symbols", len(symbols))
	}
	quotes := make(map[string]model.Quote)
	failures := make(map[string]error)
	for line := range strings.SplitSeq(string(decoded), ";") {
		key, data, ok := strings.Cut(strings.TrimSpace(line), `="`)
		if !ok {
			continue
		}
		symbol, known := requested[key]
		if !known {
			continue
		}
		if !strings.HasSuffix(data, `"`) {
			failures[symbol] = logging.Error(ctx, s.log(ctx), "quote row truncated", errors.New("the row ended before its closing quote"), "symbol", symbol, "provider", "tencent", "stage", "parse")
			continue
		}
		quote, reason := parseQuote(symbol, strings.Split(strings.TrimSuffix(data, `"`), "~"))
		if reason != nil {
			failures[symbol] = logging.Error(ctx, s.log(ctx), "quote row unreadable", reason, "symbol", symbol, "provider", "tencent", "stage", "parse")
			continue
		}
		quotes[symbol] = quote
		delete(failures, symbol)
	}
	for _, symbol := range symbols {
		if _, ok := quotes[symbol]; ok {
			continue
		}
		if _, ok := failures[symbol]; ok {
			continue
		}
		failures[symbol] = logging.Error(ctx, s.log(ctx), "quote row missing", errors.New("the provider returned no row for the symbol"), "symbol", symbol, "provider", "tencent", "stage", "lookup", "body", snippet(string(decoded)))
	}
	for _, symbol := range symbols {
		if failure, ok := failures[symbol]; ok {
			return quotes, failure
		}
	}
	return quotes, nil
}

// snippet keeps the beginning of a response body, so that a record shows what
// the provider answered without carrying the whole body.
func snippet(body string) string {
	const limit = 200
	body = strings.TrimSpace(body)
	if len(body) <= limit {
		return body
	}
	return body[:limit] + "..."
}

// parseQuote reads one quote row and returns the reason when the row cannot
// be used, so that a caller reports why the quote is unavailable.
func parseQuote(symbol string, f []string) (model.Quote, error) {
	var empty model.Quote
	if len(f) < 35 {
		return empty, fmt.Errorf("the row held %d fields", len(f))
	}
	name := strings.TrimSpace(f[1])
	if name == "" {
		return empty, errors.New("the row held no name")
	}
	if strings.ContainsRune(f[1], utf8.RuneError) {
		return empty, errors.New("the name was not valid text")
	}
	if utf8.RuneCountInString(f[1]) > 128 {
		return empty, fmt.Errorf("the name held %d characters", utf8.RuneCountInString(f[1]))
	}
	code := f[2]
	layout, currency := "20060102150405", "CNY"
	switch symbol[:2] {
	case "HK":
		layout, currency = "2006/01/02 15:04:05", "HKD"
	case "US":
		code, _, _ = strings.Cut(code, ".")
		layout, currency = time.DateTime, "USD"
	}
	if code != symbol[3:] {
		return empty, fmt.Errorf("the row held the code %q", code)
	}
	at, err := time.ParseInLocation(layout, f[30], model.ExchangeZone(currency))
	if err != nil {
		return empty, fmt.Errorf("the row held the invalid time %q", f[30])
	}
	if at.Unix() <= 0 {
		return empty, fmt.Errorf("the row held the time %q", f[30])
	}
	for _, v := range []string{f[3], f[4], f[5], f[33], f[34], strings.TrimPrefix(f[32], "-")} {
		if !decimal.MatchString(v) {
			return empty, fmt.Errorf("the row held the invalid number %q", v)
		}
	}
	if strings.Trim(f[3], "0.") == "" {
		return empty, fmt.Errorf("the row held the price %q", f[3])
	}
	if !volume.MatchString(f[6]) {
		return empty, fmt.Errorf("the row held the invalid volume %q", f[6])
	}
	units, _, _ := strings.Cut(f[6], ".")
	n, err := strconv.ParseInt(units, 10, 64)
	if err != nil {
		return empty, fmt.Errorf("the row held the invalid volume %q", f[6])
	}
	return model.Quote{
		Symbol: symbol, Name: f[1], Currency: currency, OpenTime: at.UTC(),
		Price: f[3], PreviousClose: f[4], Open: f[5], High: f[33], Low: f[34], ChangePercent: f[32], Volume: n,
	}, nil
}
