package service

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/pkg/db"
)

// PullMinutes only accepts stocks on the caller's watchlist.
func (s *Service) PullMinutes(ctx context.Context, userID int64, input string, start, end time.Time) ([]market.MinuteResult, error) {
	if start.IsZero() || start.After(end) || end.After(time.Now()) || !start.Equal(start.Truncate(time.Minute)) || !end.Equal(end.Truncate(time.Minute)) {
		return nil, market.ErrRange
	}
	symbols, err := s.userWatchSymbols(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list watched symbols: %w", err)
	}
	if input != "" {
		symbol, err := normalize(input)
		if err != nil || !slices.Contains(symbols, symbol) {
			return nil, market.ErrSymbol
		}
		symbols = []string{symbol}
	}
	stocks, err := s.stocksForSymbols(ctx, symbols)
	if err != nil {
		return nil, err
	}
	run := s.begin(ctx, "pull", "manual", userID, time.Now())
	defer run.end(ctx)
	run.Total = len(symbols)
	var results []market.MinuteResult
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

func (s *Service) stocksForSymbols(ctx context.Context, symbols []string) ([]*model.Stock, error) {
	if len(symbols) == 0 {
		return nil, nil
	}
	stocks, err := s.stocks.Find(ctx, nil, db.WithWhere("symbol IN ?", symbols), db.WithOrder("symbol", nil))
	if err != nil {
		return nil, fmt.Errorf("load watched stocks: %w", err)
	}
	if len(stocks) != len(symbols) {
		return nil, fmt.Errorf("missing stock for watched symbol")
	}
	return stocks, nil
}

func (s *Service) syncMinutes(ctx context.Context, stock *model.Stock, start, end time.Time, days int) market.MinuteResult {
	symbol := stock.Symbol
	result := market.MinuteResult{Symbol: symbol, Source: "eastmoney"}
	lines, err := s.fetchMinutes(ctx, symbol, days)
	var rows []model.MinuteKLine
	if err == nil {
		rows, err = parseMinutes(stock.ID, lines, start, end)
	}
	if err != nil && ctx.Err() == nil {
		result.FallbackReason = reason(err)
		result.Source = "tencent"
		rows, err = s.tencentMinutes(ctx, stock, start, end, days)
	}
	if err != nil || len(rows) == 0 {
		result.Err = err
		return result
	}
	if err := s.minutes.SaveMinutes(ctx, rows); err != nil {
		result.ErrorStage = "分钟线写入失败"
		result.Err = fmt.Errorf("save minute data: %w", err)
		return result
	}
	result.Count = len(rows)
	result.First = rows[0].OpenTime.In(beijing)
	result.Last = rows[len(rows)-1].OpenTime.In(beijing)
	return result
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
func (s *Service) RunMinuteSync(ctx context.Context, logger *slog.Logger) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case planned := <-ticker.C:
			s.syncWatched(ctx, logger, time.Now(), planned)
		}
	}
}

func (s *Service) syncWatched(ctx context.Context, logger *slog.Logger, now, planned time.Time) {
	run := s.begin(ctx, "minutes", "timer", 0, planned)
	defer run.end(ctx)
	symbols, err := s.watchSymbols(ctx, nil)
	if err != nil {
		run.Message = "读取自选股失败"
		logger.Error("list stocks for minute sync", "error", err)
		return
	}
	hours, err := s.schedules(ctx)
	if err != nil {
		run.Message = "读取交易时段失败"
		logger.Error("load trading hours for minute sync", "error", err)
		return
	}
	stocks, err := s.stocksForSymbols(ctx, symbols)
	if err != nil {
		run.Message = "读取股票失败"
		logger.Error("load watched stocks", "error", err)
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
			logger.Error("read last minute", "symbol", symbol, "error", err)
			continue
		}
		if last.After(start) {
			start = last
		}
		result := s.syncMinutes(ctx, stock, start, now, 1)
		run.add(began, result)
		if result.Err != nil && ctx.Err() == nil {
			logger.Warn("minute sync failed", "symbol", symbol, "error", result.Err)
		}
	}
}
