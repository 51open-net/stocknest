package market

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/51open-net/stocknest/internal/module/market/model"
)

var (
	ErrExchange       = errors.New("invalid exchange")
	ErrExchangeExists = errors.New("exchange already exists")
	ErrTradingHours   = errors.New("invalid trading hours")
	ErrDataSources    = errors.New("invalid data sources")
	ErrSymbol         = errors.New("invalid stock symbol")
	ErrStockName      = errors.New("invalid stock name")
	ErrUnavailable    = errors.New("quotes unavailable")
	ErrRange          = errors.New("invalid minute range")
	ErrSort           = errors.New("invalid sort")
)

// Sort fields accepted by stock list queries.
const (
	SortSymbol     = "symbol"
	SortMarket     = "market"
	SortCollection = "collection"
	SortStatus     = "status"
	SortAttempt    = "attempt"
	SortSuccess    = "success"
	SortLatest     = "latest"
	SortFailures   = "failures"
)

// SortField selects one field and the direction it orders results in.
type SortField struct {
	Field      string
	Descending bool
}

// Sort lists the fields that order a result, most significant first.
type Sort []SortField

// ParseSort reads a comma-separated sort expression such as "collection,-market".
// A leading "-" orders descending, blank segments are ignored, and an empty
// expression selects the default order. It returns ErrSort for an unsupported
// or repeated field.
func ParseSort(expr string, fields ...string) (Sort, error) {
	var sort Sort
	seen := make(map[string]bool, len(fields))
	for segment := range strings.SplitSeq(expr, ",") {
		segment = strings.TrimSpace(segment)
		if segment == "" {
			continue
		}
		field := strings.TrimPrefix(segment, "-")
		if !slices.Contains(fields, field) || seen[field] {
			return nil, ErrSort
		}
		seen[field] = true
		sort = append(sort, SortField{Field: field, Descending: segment != field})
	}
	return sort, nil
}

// StockMatch identifies one listing in a provider search.
type StockMatch struct {
	Symbol, Name string
}

// MinuteResult reports the outcome of one collection attempt.
type MinuteResult struct {
	FallbackReason, ErrorStage string
	Symbol                     string
	Source                     string
	Count                      int
	First, Last                time.Time
	Err                        error
}

// TradingDay identifies a stock's half-open trading date in UTC.
type TradingDay struct {
	StockID    int64
	Start, End time.Time
}

// KLineAggregator applies corrections inside the minute write transaction.
type KLineAggregator interface {
	Update(KLineTx, []model.MinuteKLine) error
}

// KLines includes stored lines and provisional lines with ID zero.
type KLines struct {
	Hours []model.HourKLine
	Day   *model.DayKLine
}

//go:generate mockgen -source $GOFILE -destination ./service_mock.go -package $GOPACKAGE

// Service manages the stock catalog and synchronizes shared market data.
type Service interface {
	RunMonitor(context.Context, *slog.Logger, bool)
	CollectionOverview(context.Context) (Overview, error)
	ListTaskRuns(context.Context, RunQuery) ([]*model.TaskRun, int64, error)
	GetTaskRun(context.Context, int64) (*model.TaskRun, []*model.TaskItem, error)
	StockStatus(context.Context, string) ([]StockStatus, error)
	ListExchanges(ctx context.Context) ([]*model.Exchange, error)
	AddExchange(ctx context.Context, exchange model.Exchange) (*model.Exchange, error)
	SetTradingHours(ctx context.Context, code string, sessions []model.TradingSession) (*model.Exchange, error)
	SetExchangeSettings(ctx context.Context, code string, sessions []model.TradingSession, primarySource string, backupSources []string) (*model.Exchange, error)
	PreviewStock(ctx context.Context, input string) (*model.Stock, error)
	SearchStocks(ctx context.Context, name string) ([]StockMatch, error)
	AddStock(ctx context.Context, input string) (*model.Stock, error)
	DeleteStock(ctx context.Context, input string) error
	ListStocks(ctx context.Context, req ListStocksRequest) ([]*model.Stock, error)
	SetStockCollection(ctx context.Context, symbol string, enabled bool) (*model.Stock, error)
	ListQuotes(ctx context.Context) ([]model.Quote, error)
	PullMinutes(ctx context.Context, userID int64, input string, start, end time.Time) ([]MinuteResult, error)
	RunMinuteSync(ctx context.Context, logger *slog.Logger)
	RunKLineSync(ctx context.Context, logger *slog.Logger)
	GetMinutes(ctx context.Context, symbol, date string) ([]model.MinuteKLine, error)
	GetKLines(ctx context.Context, symbol, date string) (KLines, error)
}

// ListStocksRequest selects the order of the shared stock catalog.
type ListStocksRequest struct {
	// SortBy is a comma-separated field list such as "collection,-market".
	// A leading "-" orders descending and unsupported fields are ignored.
	SortBy string
}

type RunQuery struct {
	Task, Status, Symbol       string
	Start, End, Page, PageSize int64
}

type Overview struct {
	Now                              int64
	Schedules                        []ScheduleStatus
	Today, Missed, Success, Attempts int
	Incomplete                       bool
}
type ScheduleStatus struct {
	Instance, Task, Status       string
	Heartbeat, Next, LastSuccess int64
	Last                         *model.TaskRun
	Timeline                     []*model.TaskRun
}

type StockStatus struct {
	CollectionEnabled        bool
	ExchangeID               int64
	Symbol, Name, Status     string
	Attempt, Success, Latest int64
	Failures                 int
}
