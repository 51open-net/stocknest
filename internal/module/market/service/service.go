package service

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"slices"
	"sync/atomic"
	"time"

	"github.com/samber/do/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/51open-net/stocknest/internal/config"
	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/dao"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/pkg/db"
)

type Service struct {
	runs         market.TaskRunDAO
	items        market.TaskItemDAO
	states       market.TaskStateDAO
	instance     string
	recordError  atomic.Int64
	delay, stale int
	exchanges    market.ExchangeDAO
	stocks       market.StockDAO
	watches      market.WatchDAO
	quotes       market.QuoteDAO
	minutes      market.MinuteKLineDAO
	client       *http.Client
}

var _ market.Service = (*Service)(nil)

func New(i do.Injector) (market.Service, error) {
	conn, err := do.Invoke[*gorm.DB](i)
	if err != nil {
		return nil, fmt.Errorf("get market database: %w", err)
	}
	cfg, _ := do.Invoke[config.Config](i)
	return &Service{
		runs: dao.NewTaskRunDao(conn), items: dao.NewTaskItemDao(conn), states: dao.NewTaskStateDao(conn),
		instance: rand.Text()[:12], delay: cfg.Market.DelayMinutes, stale: cfg.Market.StaleMinutes,
		exchanges: dao.NewExchangeDao(conn),
		stocks:    dao.NewStockDao(conn),
		watches:   dao.NewWatchDao(conn),
		quotes:    dao.NewQuoteDao(conn),
		minutes:   dao.NewMinuteKLineDao(conn, KLineAggregator{}),
		client:    &http.Client{Timeout: 8 * time.Second},
	}, nil
}

func (s *Service) ListStocks(ctx context.Context) ([]*model.Stock, error) {
	return s.stocks.Find(ctx, nil, db.WithOrder("-created_at,symbol", nil))
}

func (s *Service) AddStock(ctx context.Context, input string) (*model.Stock, error) {
	symbol, err := normalize(input)
	if err != nil {
		return nil, err
	}
	existing, err := s.stocks.Find(ctx, &model.StockFilter{Symbol: db.Eq(symbol)})
	if err != nil {
		return nil, fmt.Errorf("look up stock: %w", err)
	}
	if len(existing) > 0 {
		return existing[0], nil
	}
	q, err := s.fetchQuote(ctx, symbol)
	if err != nil {
		return nil, err
	}
	stock, err := s.stockForQuote(ctx, q)
	if err != nil {
		return nil, err
	}
	if err := s.stocks.Create(ctx, stock, db.WithClauses(clause.OnConflict{DoNothing: true})); err != nil {
		return nil, fmt.Errorf("add stock: %w", err)
	}
	if stock.ID == 0 {
		return s.stocks.FindOne(ctx, &model.StockFilter{Symbol: db.Eq(symbol)})
	}
	return stock, nil
}

func (s *Service) List(ctx context.Context, userID int64) ([]model.Quote, error) {
	return s.quotes.Latest(ctx, userID)
}

func (s *Service) Follow(ctx context.Context, userID int64, input string) error {
	symbol, err := normalize(input)
	if err != nil {
		return err
	}
	q, err := s.fetchQuote(ctx, symbol)
	if err != nil {
		return err
	}
	stock, err := s.stockForQuote(ctx, q)
	if err != nil {
		return err
	}
	return s.watches.Follow(ctx, userID, stock, q)
}

func (s *Service) stockForQuote(ctx context.Context, q model.Quote) (*model.Stock, error) {
	e, err := s.exchanges.FindOne(ctx, &model.ExchangeFilter{Code: db.Eq(symbolExchange(q.Symbol))})
	if err != nil {
		return nil, fmt.Errorf("find exchange for %s: %w", q.Symbol, err)
	}
	return &model.Stock{ExchangeID: e.ID, Symbol: q.Symbol, Name: q.Name, Currency: q.Currency}, nil
}

func (s *Service) fetchQuote(ctx context.Context, symbol string) (model.Quote, error) {
	quotes, err := s.fetch(ctx, []string{symbol})
	if err != nil {
		return model.Quote{}, fmt.Errorf("%w: %w", market.ErrUnavailable, err)
	}
	q, ok := quotes[symbol]
	if !ok {
		return model.Quote{}, market.ErrUnavailable
	}
	return q, nil
}

func (s *Service) Unfollow(ctx context.Context, userID int64, input string) error {
	symbol, err := normalize(input)
	if err != nil {
		return err
	}
	_, err = s.watches.Delete(ctx, &model.WatchFilter{UserID: db.Eq(userID), Symbol: db.Eq(symbol)})
	return err
}

func (s *Service) userWatchSymbols(ctx context.Context, userID int64) ([]string, error) {
	return s.watchSymbols(ctx, &model.WatchFilter{UserID: db.Eq(userID)})
}

func (s *Service) watchSymbols(ctx context.Context, filter *model.WatchFilter) ([]string, error) {
	rows, err := s.watches.Find(ctx, filter, db.WithField("DISTINCT symbol"), db.WithOrder("symbol", nil))
	if err != nil {
		return nil, err
	}
	symbols := make([]string, len(rows))
	for i, row := range rows {
		symbols[i] = row.Symbol
	}
	return symbols, nil
}

// Refresh keeps the last known price for missing or invalid quotes.
func (s *Service) Refresh(ctx context.Context, userID int64) ([]string, error) {
	symbols, err := s.userWatchSymbols(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list watched symbols: %w", err)
	}
	run := s.begin(ctx, "quotes", "manual", userID, time.Now())
	defer run.end(ctx)
	run.Total = len(symbols)
	var failed []string
	for batch := range slices.Chunk(symbols, 50) {
		started := time.Now()
		quotes, err := s.fetch(ctx, batch)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			for _, symbol := range batch {
				run.add(started, market.MinuteResult{Symbol: symbol, Source: "tencent", Err: err})
			}
			failed = append(failed, batch...)
			continue
		}
		var rows []model.Quote
		for _, symbol := range batch {
			if q, ok := quotes[symbol]; ok {
				rows = append(rows, q)
			} else {
				run.add(started, market.MinuteResult{Symbol: symbol, Source: "tencent"})
				failed = append(failed, symbol)
			}
		}
		if len(rows) > 0 {
			err = s.quotes.SaveQuotes(ctx, rows)
			for _, row := range rows {
				result := market.MinuteResult{Symbol: row.Symbol, Source: "tencent", Err: err, ErrorStage: "快照写入失败"}
				if err == nil {
					result.Count = 1
					result.First = row.OpenTime
					result.Last = row.OpenTime
				}
				run.add(started, result)
			}
			if err != nil {
				run.Message = "快照写入失败"
				return nil, fmt.Errorf("save quotes: %w", err)
			}
		}
	}
	return failed, nil
}
