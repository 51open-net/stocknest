package service

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/samber/do/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/51open-net/stocknest/internal/config"
	"github.com/51open-net/stocknest/internal/logging"
	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/dao"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/internal/module/market/service/provider"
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
	providers    []provider.Provider
	logger       *slog.Logger
}

// baseLogger returns the service logger, or the default logger when the
// service was built without one.
func (s *Service) baseLogger() *slog.Logger {
	if s.logger == nil {
		return slog.Default()
	}
	return s.logger
}

// log returns the service logger with the attributes of the current request,
// so that a service record links to the request that caused it.
func (s *Service) log(ctx context.Context) *slog.Logger {
	return s.baseLogger().With(logging.ContextAttrs(ctx)...)
}

var _ market.Service = (*Service)(nil)

func New(i do.Injector) (market.Service, error) {
	conn, err := do.Invoke[*gorm.DB](i)
	if err != nil {
		return nil, fmt.Errorf("get market database: %w", err)
	}
	cfg, _ := do.Invoke[config.Config](i)
	logger, logErr := do.Invoke[*slog.Logger](i)
	if logErr != nil {
		logger = slog.Default()
	}
	client := &http.Client{Timeout: 8 * time.Second}
	privateKey := cfg.Market.FutuPrivateKey
	if path := strings.TrimSpace(cfg.Market.FutuPrivateKeyFile); path != "" {
		contents, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, fmt.Errorf("read futu private key: %w", readErr)
		}
		privateKey = string(contents)
	}
	moduleLogger := logger.With("module", "market")
	return &Service{
		runs: dao.NewTaskRunDao(conn), items: dao.NewTaskItemDao(conn), states: dao.NewTaskStateDao(conn),
		instance: rand.Text()[:12], delay: cfg.Market.DelayMinutes, stale: cfg.Market.StaleMinutes,
		exchanges: dao.NewExchangeDao(conn),
		stocks:    dao.NewStockDao(conn),
		quotes:    dao.NewQuoteDao(conn),
		minutes:   dao.NewMinuteKLineDao(conn, KLineAggregator{}),
		client:    client,
		logger:    moduleLogger,
		providers: []provider.Provider{
			provider.NewEastmoney(client, moduleLogger),
			provider.NewFutu(client, moduleLogger, cfg.Market.FutuAPIKey, privateKey),
			provider.NewYahoo(client, moduleLogger),
			provider.NewTencent(client, moduleLogger),
		},
	}, nil
}

// ListStocks returns the shared catalog in the order selected by the request.
func (s *Service) ListStocks(ctx context.Context, req *model.ListStocksRequest) ([]*model.Stock, int, error) {
	opts := []db.Option{
		db.WithField("market_stocks.*, market_exchanges.name AS market, market_stocks.collection_enabled AS collection"),
		db.WithJoin("LEFT JOIN market_exchanges ON market_exchanges.id = market_stocks.exchange_id"),
		db.WithOrder(req.SortBy, model.StockSortFields),
	}
	opts = append(opts, listPaging(req.Page, req.PageSize)...)
	rows, err := s.stocks.Find(ctx, nil, opts...)
	if err != nil {
		return nil, 0, logging.Error(ctx, s.log(ctx), "list stocks failed", err, "sort_by", req.SortBy)
	}
	total := 0
	if req.Count {
		count, err := s.stocks.Count(ctx, nil)
		if err != nil {
			return nil, 0, logging.Error(ctx, s.log(ctx), "count stocks failed", err)
		}
		total = int(count)
	}
	return rows, total, nil
}

// PreviewStock returns the existing stock or an unsaved provider result with ID zero.
func (s *Service) PreviewStock(ctx context.Context, input string) (*model.Stock, error) {
	symbol, err := normalize(input)
	if err != nil {
		return nil, err
	}
	existing, err := s.stocks.Find(ctx, &model.StockFilter{Symbol: db.Eq(symbol)})
	if err != nil {
		return nil, logging.Error(ctx, s.log(ctx), "look up stock failed", err, "symbol", symbol)
	}
	if len(existing) > 0 {
		return existing[0], nil
	}
	q, err := s.fetchQuote(ctx, symbol)
	if err != nil {
		return nil, err
	}
	return s.stockForQuote(ctx, q)
}

func (s *Service) AddStock(ctx context.Context, input string) (*model.Stock, error) {
	stock, err := s.PreviewStock(ctx, input)
	if err != nil || stock.ID != 0 {
		return stock, err
	}
	if err := s.stocks.Create(ctx, stock, db.WithClauses(clause.OnConflict{DoNothing: true})); err != nil {
		return nil, logging.Error(ctx, s.log(ctx), "add stock failed", err, "symbol", stock.Symbol)
	}
	if stock.ID == 0 {
		row, err := s.stocks.FindOne(ctx, &model.StockFilter{Symbol: db.Eq(stock.Symbol)})
		if err != nil {
			return nil, logging.Error(ctx, s.log(ctx), "read added stock failed", err, "symbol", stock.Symbol)
		}
		return row, nil
	}
	return stock, nil
}

func (s *Service) DeleteStock(ctx context.Context, input string) error {
	symbol, err := normalize(input)
	if err != nil {
		return err
	}
	deleted, err := s.stocks.Delete(ctx, &model.StockFilter{Symbol: db.Eq(symbol)})
	if err != nil {
		return logging.Error(ctx, s.log(ctx), "delete stock failed", err, "symbol", symbol)
	}
	if deleted == 0 {
		return market.ErrSymbol
	}
	return nil
}

func (s *Service) SetStockCollection(ctx context.Context, input string, enabled bool) (*model.Stock, error) {
	symbol, err := normalize(input)
	if err != nil {
		return nil, err
	}
	filter := &model.StockFilter{Symbol: db.Eq(symbol)}
	if _, err := s.stocks.Update(ctx, filter, map[string]any{"collection_enabled": enabled}); err != nil {
		return nil, logging.Error(ctx, s.log(ctx), "update stock collection failed", err, "symbol", symbol)
	}
	return s.findStock(ctx, symbol)
}

func (s *Service) findStock(ctx context.Context, symbol string) (*model.Stock, error) {
	stock, err := s.stocks.FindOne(ctx, &model.StockFilter{Symbol: db.Eq(symbol)})
	if db.IsRecordNotFound(err) {
		return nil, market.ErrSymbol
	}
	if err != nil {
		return nil, logging.Error(ctx, s.log(ctx), "find stock failed", err, "symbol", symbol)
	}
	return stock, nil
}

// ListQuotes returns the newest snapshot of every stock in the catalog.
func (s *Service) ListQuotes(ctx context.Context, req *model.ListQuotesRequest) ([]*model.Quote, int, error) {
	join := db.WithJoin(`JOIN market_quotes AS q ON q.symbol = s.symbol AND q.open_time = (
		SELECT MAX(h.open_time) FROM market_quotes AS h WHERE h.symbol = s.symbol
	)`)
	opts := []db.Option{
		db.WithTable("market_stocks AS s"), db.WithField("q.*"), join,
		db.WithOrder("-s.created_at,s.symbol", nil),
	}
	opts = append(opts, listPaging(req.Page, req.PageSize)...)
	rows, err := s.quotes.Find(ctx, nil, opts...)
	if err != nil {
		return nil, 0, logging.Error(ctx, s.log(ctx), "list quotes failed", err)
	}
	total := 0
	if req.Count {
		count, err := s.quotes.Count(ctx, nil, db.WithTable("market_stocks AS s"), join)
		if err != nil {
			return nil, 0, logging.Error(ctx, s.log(ctx), "count quotes failed", err)
		}
		total = int(count)
	}
	return rows, total, nil
}

func (s *Service) stockForQuote(ctx context.Context, q model.Quote) (*model.Stock, error) {
	e, err := s.exchanges.FindOne(ctx, &model.ExchangeFilter{Code: db.Eq(symbolExchange(q.Symbol))})
	if err != nil {
		return nil, logging.Error(ctx, s.log(ctx), "find exchange failed", err, "symbol", q.Symbol)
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
		return model.Quote{}, fmt.Errorf("%w: %w", market.ErrUnavailable,
			logging.Error(ctx, s.log(ctx), "quote unavailable", fmt.Errorf("the provider returned no usable row"), "symbol", symbol, "provider", "tencent"))
	}
	return q, nil
}

func (s *Service) collectionStocks(ctx context.Context) ([]*model.Stock, error) {
	filter := &model.StockFilter{CollectionEnabled: db.Eq(true)}
	stocks, err := s.stocks.Find(ctx, filter, db.WithOrder("symbol", nil))
	if err != nil {
		return nil, logging.Error(ctx, s.log(ctx), "list collection stocks failed", err)
	}
	return stocks, nil
}
