package service

import (
	"context"
	"fmt"
	"maps"
	"time"

	"github.com/51open-net/stocknest/internal/logging"
	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/pkg/db"
)

// RunKLineSync works independently of network polling, including lunch breaks
// and days when a user only imports minutes manually.
func (s *Service) RunKLineSync(ctx context.Context) {
	var last settlement
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	planned, trigger := time.Now(), "startup"
	for ctx.Err() == nil {
		run := s.begin(ctx, "settlement", trigger, 0, planned)
		err := s.settleBatch(ctx, &last, time.Now(), run)
		if err != nil {
			run.Message = "K 线结算失败"
		}
		run.end(ctx)
		if err != nil && ctx.Err() == nil && !logging.IsLogged(err) {
			logging.Record(ctx, s.log(ctx), "settle K lines failed", err)
		}
		select {
		case <-ctx.Done():
			return
		case planned = <-ticker.C:
			trigger = "timer"
		}
	}
}

type settlement struct {
	cutoff time.Time
	closed map[int64]time.Time
}

func (s *Service) settleKLines(ctx context.Context, last *settlement, now time.Time) error {
	return s.settleBatch(ctx, last, now, nil)
}

func (s *Service) settleBatch(ctx context.Context, last *settlement, now time.Time, run *recording) (err error) {
	hours, err := s.schedules(ctx)
	if err != nil {
		return err
	}
	cutoff := now.Add(-settlementDelay).UTC()
	// Track non-hour closes as well as changes to today's closing time.
	closed := make(map[int64]time.Time)
	for code, sessions := range hours {
		closeAt := sessions.sessionClose(cutoff)
		if !closeAt.After(cutoff) {
			closed[code] = closeAt
		}
	}
	if !cutoff.Truncate(time.Hour).After(last.cutoff) && maps.Equal(last.closed, closed) {
		return nil
	}
	stocks, err := s.stocks.Find(ctx, nil, db.WithWhere("id IN (SELECT stock_id FROM market_kline_minute)"))
	if err != nil {
		return logging.Error(ctx, s.log(ctx), "list settlement stocks failed", err)
	}

	if run != nil {
		run.Total = len(stocks)
	}
	for _, stock := range stocks {
		symbol := stock.Symbol
		began := time.Now()
		err := func() error {
			code := stock.ExchangeID
			sessions, ok := hours[code]
			if !ok {
				return fmt.Errorf("missing trading hours for %s", symbol)
			}
			since := last.cutoff.Truncate(time.Hour)
			// At close include stocks with no trades in the final hour.
			if !last.cutoff.IsZero() {
				day := tradingDay(stock.ID, last.cutoff, sessions.zone)
				closeAt := sessions.sessionClose(day.Start)
				if !cutoff.Before(closeAt) && !closeAt.Equal(last.closed[code]) {
					since = day.Start
				}
			}
			keys, err := s.minutes.MinuteHours(ctx, stock.ID, since)
			if err != nil {
				return err
			}
			for len(keys) > 0 {
				day := tradingDay(stock.ID, keys[0], sessions.zone)
				touched := make(map[time.Time]bool)
				closed := !sessions.sessionClose(day.Start).After(cutoff)
				for len(keys) > 0 && keys[0].Before(day.End) {
					if closed || !keys[0].Add(time.Hour).After(cutoff) {
						touched[keys[0]] = true
					}
					keys = keys[1:]
				}
				if len(touched) == 0 {
					continue
				}
				if err := s.minutes.WithKLines(ctx, true, func(tx market.KLineTx) error {
					return settleDay(tx, day, touched, closed, false)
				}); err != nil {
					return fmt.Errorf("settle %s on %s: %w", symbol, day.Start, err)
				}
			}
			return nil
		}()
		if err != nil {
			err = logging.Error(ctx, s.log(ctx), "settle K lines failed", err, "symbol", symbol, "stage", "settle")
		}
		if run != nil {
			run.add(began, market.MinuteResult{Symbol: symbol, Source: "local", Err: err, ErrorStage: "K 线结算失败"})
		}
		if err != nil {
			return err
		}
	}
	*last = settlement{cutoff: cutoff, closed: closed}
	return nil
}

func (s *Service) stockDay(ctx context.Context, input, date string, now time.Time) (market.TradingDay, error) {
	symbol, err := normalize(input)
	if err != nil {
		return market.TradingDay{}, market.ErrSymbol
	}
	stock, err := s.findStock(ctx, symbol)
	if err != nil {
		return market.TradingDay{}, err
	}
	e, err := s.exchanges.FindOneByID(ctx, stock.ExchangeID)
	if err != nil {
		return market.TradingDay{}, logging.Error(ctx, s.log(ctx), "find stock exchange failed", err, "symbol", symbol)
	}
	zone, err := time.LoadLocation(e.TimeZone)
	if err != nil {
		return market.TradingDay{}, logging.Error(ctx, s.log(ctx), "load exchange time zone failed", err, "symbol", symbol, "time_zone", e.TimeZone)
	}
	at := now
	if date != "" {
		at, err = time.ParseInLocation(time.DateOnly, date, zone)
		if err != nil || at.After(now) || at.Year() < 1000 {
			return market.TradingDay{}, market.ErrRange
		}
	}
	return tradingDay(stock.ID, at, zone), nil
}

// GetMinutes reads stored minutes in chronological order for one exchange-local date.
func (s *Service) GetMinutes(ctx context.Context, input, date string) ([]*model.MinuteKLine, error) {
	day, err := s.stockDay(ctx, input, date, time.Now())
	if err != nil {
		return nil, err
	}
	var rows []*model.MinuteKLine
	err = s.minutes.WithKLines(ctx, false, func(tx market.KLineTx) error {
		var err error
		rows, err = tx.Minutes(day.StockID, day.Start, day.End)
		return err
	})
	if err != nil {
		return nil, logging.Error(ctx, s.log(ctx), "read minutes failed", err, "stock_id", day.StockID, "date", date)
	}
	return rows, nil
}

// GetKLines returns one exchange-local date for a stock in the catalog.
func (s *Service) GetKLines(ctx context.Context, input, date string) (market.KLines, error) {
	var result market.KLines
	now := time.Now()
	day, err := s.stockDay(ctx, input, date, now)
	if err != nil {
		return result, err
	}
	err = s.minutes.WithKLines(ctx, false, func(tx market.KLineTx) error {
		var err error
		result, err = readKLines(tx, day, now)
		return err
	})
	if err != nil {
		return result, logging.Error(ctx, s.log(ctx), "read K lines failed", err, "stock_id", day.StockID, "date", date)
	}
	return result, nil
}

func readKLines(tx market.KLineTx, day market.TradingDay, now time.Time) (market.KLines, error) {
	var result market.KLines
	hours, err := tx.Hours(day)
	if err != nil {
		return result, err
	}
	daily, err := tx.Day(day)
	if err != nil {
		return result, err
	}
	if daily != nil {
		return market.KLines{Hours: hours, Day: daily}, nil
	}
	start := day.Start
	if len(hours) > 0 {
		start = hours[len(hours)-1].OpenTime.Add(time.Hour)
	}
	end := now.UTC().Truncate(time.Minute).Add(time.Minute)
	if end.After(day.End) {
		end = day.End
	}
	if start.Before(end) {
		minutes, err := tx.Minutes(day.StockID, start, end)
		if err != nil {
			return result, err
		}
		if len(minutes) > 0 {
			pending, err := hourlyLines(minutes)
			if err != nil {
				return result, err
			}
			hours = append(hours, pending...)
		}
	}
	if len(hours) == 0 {
		return result, nil
	}
	line, err := aggregate(hours, day.Start)
	if err != nil {
		return result, err
	}
	provisional := model.DayKLine(*line)
	return market.KLines{Hours: hours, Day: &provisional}, nil
}
