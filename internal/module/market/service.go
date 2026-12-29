package market

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/51open-net/stocknest/internal/module/market/model"
)

var (
	ErrExchange       = errors.New("invalid exchange")
	ErrExchangeExists = errors.New("exchange already exists")
	ErrTradingHours   = errors.New("invalid trading hours")
	ErrSymbol         = errors.New("invalid stock symbol")
	ErrUnavailable    = errors.New("quotes unavailable")
	ErrRange          = errors.New("invalid minute range")
)

// MinuteResult reports the outcome of a pull for one watched symbol.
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

// Service manages user watchlists and synchronizes shared market data.
type Service interface {
	RunMonitor(context.Context, *slog.Logger, bool)
	CollectionOverview(context.Context) (Overview, error)
	ListTaskRuns(context.Context, RunQuery) ([]*model.TaskRun, error)
	GetTaskRun(context.Context, int64) (*model.TaskRun, []*model.TaskItem, error)
	StockStatus(context.Context, int64, bool) ([]StockStatus, error)
	ListExchanges(ctx context.Context) ([]*model.Exchange, error)
	AddExchange(ctx context.Context, exchange model.Exchange) (*model.Exchange, error)
	SetTradingHours(ctx context.Context, code string, sessions []model.TradingSession) (*model.Exchange, error)
	AddStock(ctx context.Context, input string) (*model.Stock, error)
	ListStocks(ctx context.Context) ([]*model.Stock, error)
	List(ctx context.Context, userID int64) ([]model.Quote, error)
	Follow(ctx context.Context, userID int64, input string) error
	Unfollow(ctx context.Context, userID int64, input string) error
	Refresh(ctx context.Context, userID int64) ([]string, error)
	PullMinutes(ctx context.Context, userID int64, input string, start, end time.Time) ([]MinuteResult, error)
	RunMinuteSync(ctx context.Context, logger *slog.Logger)
	RunKLineSync(ctx context.Context, logger *slog.Logger)
	GetMinutes(ctx context.Context, userID int64, symbol, date string) ([]model.MinuteKLine, error)
	GetKLines(ctx context.Context, userID int64, symbol, date string) (KLines, error)
}

type RunQuery struct {
	Task, Status, Symbol string
	Start, End, Page     int64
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
	ExchangeID               int64
	Symbol, Name, Status     string
	Attempt, Success, Latest int64
	Failures                 int
}
