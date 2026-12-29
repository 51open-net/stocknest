package market

import (
	"context"
	"time"

	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/pkg/db"
)

//go:generate mockgen -source $GOFILE -destination ./dao_mock.go -package $GOPACKAGE

type ExchangeDAO interface {
	Find(context.Context, *model.ExchangeFilter, ...db.Option) ([]*model.Exchange, error)
	FindOne(context.Context, *model.ExchangeFilter, ...db.Option) (*model.Exchange, error)
	FindOneByID(context.Context, int64) (*model.Exchange, error)
	Create(context.Context, *model.Exchange, ...db.Option) error
	Save(context.Context, *model.Exchange, ...db.Option) error
}

type StockDAO interface {
	FindOne(context.Context, *model.StockFilter, ...db.Option) (*model.Stock, error)
	Find(context.Context, *model.StockFilter, ...db.Option) ([]*model.Stock, error)
	Create(context.Context, *model.Stock, ...db.Option) error
}

type WatchDAO interface {
	Follow(ctx context.Context, userID int64, stock *model.Stock, q model.Quote) error
	Create(context.Context, *model.Watch, ...db.Option) error
	Find(context.Context, *model.WatchFilter, ...db.Option) ([]*model.Watch, error)
	Count(context.Context, *model.WatchFilter, ...db.Option) (int64, error)
	Delete(context.Context, *model.WatchFilter) (int64, error)
}

type QuoteDAO interface {
	Latest(ctx context.Context, userID int64) ([]model.Quote, error)
	SaveQuotes(ctx context.Context, quotes []model.Quote) error
}

type MinuteKLineDAO interface {
	Find(context.Context, *model.KLineFilter, ...db.Option) ([]*model.MinuteKLine, error)
	SaveMinutes(ctx context.Context, rows []model.MinuteKLine) error
	WithKLines(ctx context.Context, write bool, fn func(KLineTx) error) error
	MinuteStocks(ctx context.Context) ([]*model.Stock, error)
	MinuteHours(ctx context.Context, stockID int64, since time.Time) ([]time.Time, error)
}

// KLineTx scopes ordered reads and aggregate writes to one database transaction.
type KLineTx interface {
	StockExchange(stockID int64) (*model.Exchange, error)
	Minutes(stockID int64, start, end time.Time) ([]model.MinuteKLine, error)
	Hours(day TradingDay) ([]model.HourKLine, error)
	Day(day TradingDay) (*model.DayKLine, error)
	SaveHours([]model.HourKLine) error
	SaveDay(*model.DayKLine) error
}

type HourKLineDAO interface {
	CreateInBatches(context.Context, []model.HourKLine, int, ...db.Option) error
}

type TaskRunDAO interface {
	Create(context.Context, *model.TaskRun, ...db.Option) error
	Save(context.Context, *model.TaskRun, ...db.Option) error
	Finish(context.Context, *model.TaskRun, []model.TaskItem) error
	Find(context.Context, *model.TaskRunFilter, ...db.Option) ([]*model.TaskRun, error)
	FindOneByID(context.Context, int64) (*model.TaskRun, error)
	List(context.Context, RunQuery) ([]*model.TaskRun, error)
	Maintain(context.Context, int64) error
}

type TaskItemDAO interface {
	CreateInBatches(context.Context, []model.TaskItem, int, ...db.Option) error
	Find(context.Context, *model.TaskItemFilter, ...db.Option) ([]*model.TaskItem, error)
	StockStats(context.Context, []string) ([]StockStatus, error)
}

type TaskStateDAO interface {
	Save(context.Context, *model.TaskState, ...db.Option) error
	Find(context.Context, *model.TaskStateFilter, ...db.Option) ([]*model.TaskState, error)
	Delete(context.Context, *model.TaskStateFilter) (int64, error)
}

type DayKLineDAO interface {
	Create(context.Context, *model.DayKLine, ...db.Option) error
}
