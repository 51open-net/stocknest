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

func (s *Service) SetStockCollection(ctx context.Context, input string, enabled bool) (*model.Stock, error) {
	symbol, err := normalize(input)
	if err != nil {
		return nil, err
	}
	filter := &model.StockFilter{Symbol: db.Eq(symbol)}
	if _, err := s.stocks.Update(ctx, filter, map[string]any{"collection_enabled": enabled}); err != nil {
		return nil, fmt.Errorf("update stock collection: %w", err)
	}
	return s.findStock(ctx, symbol)
}

func (s *Service) findStock(ctx context.Context, symbol string) (*model.Stock, error) {
	stock, err := s.stocks.FindOne(ctx, &model.StockFilter{Symbol: db.Eq(symbol)})
	if db.IsRecordNotFound(err) {
		return nil, market.ErrSymbol
	}
	if err != nil {
		return nil, fmt.Errorf("find stock: %w", err)
	}
	return stock, nil
}

func (s *Service) ListQuotes(ctx context.Context) ([]model.Quote, error) {
	return s.quotes.Latest(ctx)
}

func (s *Service) stockForQuote(ctx context.Context, q model.Quote) (*model.Stock, error) {
	e, err := s.exchanges.FindOne(ctx, &model.ExchangeFilter{Code: db.Eq(symbolExchange(q.Symbol))})
	if err != nil {
		return nil, fmt.Errorf("find exchange for %s: %w", q.Symbol, err)
	}
	return &model.Stock{CollectionEnabled: true, ExchangeID: e.ID, Symbol: q.Symbol, Name: q.Name, Currency: q.Currency}, nil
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

func (s *Service) collectionStocks(ctx context.Context, input string) ([]*model.Stock, error) {
	filter := &model.StockFilter{CollectionEnabled: db.Eq(true)}
	if input != "" {
		symbol, err := normalize(input)
		if err != nil {
			return nil, err
		}
		filter.Symbol = db.Eq(symbol)
	}
	stocks, err := s.stocks.Find(ctx, filter, db.WithOrder("symbol", nil))
	if err != nil {
		return nil, fmt.Errorf("list enabled stocks: %w", err)
	}
	if input != "" && len(stocks) == 0 {
		return nil, market.ErrSymbol
	}
	return stocks, nil
}

// Refresh keeps the last known price for missing or invalid quotes.
func (s *Service) Refresh(ctx context.Context, userID int64) ([]string, error) {
	stocks, err := s.collectionStocks(ctx, "")
	if err != nil {
		return nil, err
	}
	symbols := make([]string, len(stocks))
	for i, stock := range stocks {
		symbols[i] = stock.Symbol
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
