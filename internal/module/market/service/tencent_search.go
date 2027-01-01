package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/51open-net/stocknest/internal/logging"
	"github.com/51open-net/stocknest/internal/module/market"
)

func (s *Service) SearchStocks(ctx context.Context, name string) ([]market.StockMatch, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 64 {
		return nil, market.ErrStockName
	}
	endpoint := "https://smartbox.gtimg.cn/s3/?t=all&q=" + url.QueryEscape(name)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, logging.Error(ctx, s.log(ctx), "create stock search request failed", err, "name", name)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, logging.Error(ctx, s.log(ctx), "search stocks failed", fmt.Errorf("search stocks: %w", err), "name", name)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, logging.Error(ctx, s.log(ctx), "stock search rejected", fmt.Errorf("stock search HTTP status %d", resp.StatusCode), "status", resp.StatusCode, "name", name)
	}
	const limit = 64 << 10
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, logging.Error(ctx, s.log(ctx), "read stock search failed", fmt.Errorf("read stock search: %w", err), "name", name)
	}
	if len(body) > limit {
		return nil, logging.Error(ctx, s.log(ctx), "stock search response too large", errors.New("stock search response too large"), "name", name)
	}
	matches, err := parseStockMatches(string(body))
	if err != nil {
		return nil, logging.Error(ctx, s.log(ctx), "parse stock search failed", err, "name", name)
	}
	return matches, nil
}

func parseStockMatches(body string) ([]market.StockMatch, error) {
	// Tencent wraps a JSON string containing ^-separated records in v_hint=.
	raw, ok := strings.CutPrefix(strings.TrimSpace(body), "v_hint=")
	if !ok || !strings.HasPrefix(raw, `"`) {
		return nil, fmt.Errorf("invalid stock search response")
	}
	var hints string
	if err := json.Unmarshal([]byte(strings.TrimSuffix(raw, ";")), &hints); err != nil {
		return nil, fmt.Errorf("decode stock search: %w", err)
	}
	var matches []market.StockMatch
	seen := make(map[string]bool)
	for record := range strings.SplitSeq(hints, "^") {
		fields := strings.Split(record, "~")
		if len(fields) < 5 || (fields[4] != "GP" && fields[4] != "GP-A") {
			continue
		}
		exchange, code, name := fields[0], fields[1], strings.TrimSpace(fields[2])
		if exchange == "us" {
			code, _, _ = strings.Cut(code, ".")
		}
		symbol, err := normalize(exchange + "." + code)
		if err != nil || seen[symbol] || name == "" || strings.ContainsRune(name, utf8.RuneError) {
			continue
		}
		seen[symbol] = true
		matches = append(matches, market.StockMatch{Symbol: symbol, Name: name})
	}
	return matches, nil
}
