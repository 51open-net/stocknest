// Package provider contains the external market data providers.
package provider

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/51open-net/stocknest/internal/logging"
	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
)

// Provider fetches minute bars for one stock from an external market data API.
// Providers return only rows inside the requested time range.
type Provider interface {
	Name() string
	FetchMinutes(context.Context, *model.Stock, time.Time, time.Time, int) ([]model.MinuteKLine, error)
}

// base holds the logger of a provider. Every provider records why it could
// not deliver data, so that a caller reports a cause instead of a bare
// "unavailable" error.
type base struct {
	logger *slog.Logger
	name   string
}

// log returns the provider logger with the attributes of the current request.
func (b base) log(ctx context.Context) *slog.Logger {
	logger := b.logger
	if logger == nil {
		logger = slog.Default()
	}
	return logger.With(logging.ContextAttrs(ctx)...)
}

// failure records why the provider could not deliver data and returns the
// error the caller receives. The error keeps the market error, so the caller
// still reports the source as unavailable.
func (b base) failure(ctx context.Context, symbol, stage string, reason error) error {
	recorded := logging.Error(ctx, b.log(ctx), "fetch minutes failed", reason, "symbol", symbol, "provider", b.name, "stage", stage)
	return fmt.Errorf("%w: %w", market.ErrUnavailable, recorded)
}

// skip returns the market error for a symbol the provider cannot serve, such
// as a listing outside its markets or a symbol without data. The source is
// skipped on purpose, so the failure leaves no error record.
func (b base) skip(symbol string, reason error) error {
	return fmt.Errorf("%w: %w", market.ErrUnavailable, reason)
}

// providerLogger returns the logger of one provider with its name attached.
func providerLogger(logger *slog.Logger, name string) *slog.Logger {
	if logger == nil {
		logger = slog.Default()
	}
	return logger.With("module", "market", "provider", name)
}

func clientOrDefault(client *http.Client) *http.Client {
	if client == nil {
		return http.DefaultClient
	}
	return client
}
