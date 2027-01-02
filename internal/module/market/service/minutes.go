package service

import (
	"context"
	"strings"
	"time"

	"github.com/51open-net/stocknest/internal/logging"
	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/internal/module/market/service/provider"
	"github.com/51open-net/stocknest/pkg/db"
)

// PullMinutes fetches historical minute data for selected enabled stocks, or
// all enabled stocks when input is empty.
func (s *Service) PullMinutes(ctx context.Context, userID int64, input string, start, end time.Time) ([]market.MinuteResult, error) {
	if start.IsZero() || start.After(end) || end.After(time.Now()) || !start.Equal(start.Truncate(time.Minute)) || !end.Equal(end.Truncate(time.Minute)) {
		return nil, market.ErrRange
	}
	stocks, err := s.collectionStocks(ctx)
	if err != nil {
		return nil, err
	}
	if input != "" {
		selected := make(map[string]struct{})
		for raw := range strings.SplitSeq(input, ",") {
			symbol, err := normalize(raw)
			if err != nil {
				return nil, market.ErrSymbol
			}
			selected[symbol] = struct{}{}
		}
		if len(selected) == 0 {
			return nil, market.ErrSymbol
		}
		filtered := stocks[:0]
		for _, stock := range stocks {
			if _, ok := selected[stock.Symbol]; ok {
				filtered = append(filtered, stock)
			}
		}
		if len(filtered) != len(selected) {
			return nil, market.ErrSymbol
		}
		stocks = filtered
	}
	run := s.begin(ctx, "pull", "manual", userID, time.Now())
	defer run.end(ctx)
	run.Total = len(stocks)
	results := make([]market.MinuteResult, 0, len(stocks))
	for _, stock := range stocks {
		began := time.Now()
		result := s.syncMinutes(ctx, stock, start, end, 5)
		run.add(began, result)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	return results, nil
}

func (s *Service) syncMinutes(ctx context.Context, stock *model.Stock, start, end time.Time, days int) market.MinuteResult {
	symbol := stock.Symbol
	result := market.MinuteResult{Symbol: symbol}
	exchange, err := s.exchanges.FindOneByID(ctx, stock.ExchangeID)
	if err != nil {
		result.Err = logging.Error(ctx, s.log(ctx), "find exchange failed", err, "symbol", symbol)
		return result
	}
	primary, backups := exchange.PrimarySource, exchange.BackupSources
	if !exchange.SourcesConfigured {
		primary, backups = model.DefaultSources()
	}
	primary, backups, err = s.normalizeSources(primary, backups)
	if err != nil {
		result.Err = err
		return result
	}
	order := append([]string{primary}, backups...)
	var rows []model.MinuteKLine
	for i, name := range order {
		source := s.provider(name)
		if source == nil {
			result.Err = market.ErrDataSources
			return result
		}
		result.Source = name
		rows, err = source.FetchMinutes(ctx, stock, start, end, days)
		if (err == nil && len(rows) > 0) || ctx.Err() != nil || i == len(order)-1 {
			break
		}
		if err != nil && logging.IsLogged(err) {
			// The provider recorded the cause; this record only states that the
			// collection falls back to the next source. A source that merely had
			// no data leaves no record.
			logging.Warn(ctx, s.log(ctx), "minute provider fallback", "symbol", symbol, "provider", name, "reason", reason(err))
		}
		if result.FallbackReason == "" {
			if err == nil {
				result.FallbackReason = "无数据"
			} else {
				result.FallbackReason = reason(err)
			}
		}
	}
	if err != nil || len(rows) == 0 {
		if err != nil {
			result.Err = logging.Error(ctx, s.log(ctx), "fetch minutes failed", err, "symbol", symbol, "provider", result.Source)
		}
		return result
	}
	if err := s.minutes.SaveMinutes(ctx, rows); err != nil {
		result.ErrorStage = "分钟线写入失败"
		result.Err = logging.Error(ctx, s.log(ctx), "save minutes failed", err, "symbol", symbol, "stage", "write")
		return result
	}
	result.Count = len(rows)
	result.First = rows[0].OpenTime.In(beijing)
	result.Last = rows[len(rows)-1].OpenTime.In(beijing)
	return result
}

func (s *Service) provider(name string) provider.Provider {
	for _, source := range s.providers {
		if source.Name() == name {
			return source
		}
	}
	return nil
}

func (s *Service) lastMinute(ctx context.Context, stockID int64) (time.Time, error) {
	rows, err := s.minutes.Find(ctx, &model.KLineFilter{StockID: db.Eq(stockID)},
		db.WithField("open_time"), db.WithOrder("-open_time", nil), db.WithPaging(1, 1))
	if err != nil || len(rows) == 0 {
		return time.Time{}, err
	}
	return rows[0].OpenTime, nil
}

// RunMinuteSync serializes ticks and stops before the database is closed.
func (s *Service) RunMinuteSync(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case planned := <-ticker.C:
			s.syncEnabledStocks(ctx, time.Now(), planned)
		}
	}
}

func (s *Service) syncEnabledStocks(ctx context.Context, now, planned time.Time) {
	run := s.begin(ctx, "minutes", "timer", 0, planned)
	defer run.end(ctx)
	stocks, err := s.collectionStocks(ctx)
	if err != nil {
		run.Message = "读取股票库失败"
		return
	}
	hours, err := s.schedules(ctx)
	if err != nil {
		run.Message = "读取交易时段失败"
		return
	}
	for _, stock := range stocks {
		symbol := stock.Symbol
		if ctx.Err() != nil {
			return
		}
		sessions, ok := hours[stock.ExchangeID]
		if !ok || !sessions.sessionActive(now) {
			continue
		}
		began := time.Now()
		run.Total++
		// Fetch the full current session to recover from downtime, and recheck
		// the last stored minute because its price may still have been moving.
		start := sessions.at(now, sessions.sessions[0].open)
		last, err := s.lastMinute(ctx, stock.ID)
		if err != nil {
			run.add(began, market.MinuteResult{Symbol: symbol, Err: err, ErrorStage: "读取最新分钟失败"})
			logging.Record(ctx, s.log(ctx), "read last minute failed", err, "symbol", symbol)
			continue
		}
		if last.After(start) {
			start = last
		}
		result := s.syncMinutes(ctx, stock, start, now, 1)
		run.add(began, result)
		if result.Err != nil && ctx.Err() == nil && !logging.IsLogged(result.Err) {
			logging.Warn(ctx, s.log(ctx), "minute sync failed", "symbol", symbol, "error", result.Err)
		}
	}
}
