package v1

import (
	"context"
	"errors"
	"log/slog"

	"github.com/51open-net/stocknest/internal/logging"
	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/user"
)

// businessError reports whether err is an expected failure that the client
// receives as a message, so the server keeps no error record of it.
func businessError(err error) bool {
	return errors.Is(err, market.ErrSymbol) ||
		errors.Is(err, market.ErrStockName) ||
		errors.Is(err, market.ErrRange) ||
		errors.Is(err, market.ErrSort) ||
		errors.Is(err, market.ErrExchange) ||
		errors.Is(err, market.ErrExchangeExists) ||
		errors.Is(err, market.ErrTradingHours) ||
		errors.Is(err, market.ErrDataSources) ||
		errors.Is(err, user.ErrInvalidCredentials) ||
		errors.Is(err, user.ErrInvalidSession)
}

// requestLogger returns the transport logger with the request attributes.
func requestLogger(ctx context.Context, logger *slog.Logger) *slog.Logger {
	if logger == nil {
		logger = slog.Default()
	}
	return logger.With(logging.ContextAttrs(ctx)...)
}

// logFailure records a failure that no lower layer recorded, so that every
// failed request leaves exactly one record.
func logFailure(ctx context.Context, logger *slog.Logger, err error, method string, attrs ...any) {
	if err == nil || logging.IsLogged(err) || businessError(err) {
		return
	}
	logging.Error(ctx, requestLogger(ctx, logger), "request failed", err, append([]any{"method", method}, attrs...)...)
}
