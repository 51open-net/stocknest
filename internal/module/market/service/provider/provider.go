// Package provider contains the external market data providers.
package provider

import (
	"context"
	"net/http"
	"time"

	"github.com/51open-net/stocknest/internal/module/market/model"
)

// Provider fetches minute bars for one stock from an external market data API.
// Providers return only rows inside the requested time range.
type Provider interface {
	Name() string
	FetchMinutes(context.Context, *model.Stock, time.Time, time.Time, int) ([]model.MinuteKLine, error)
}

func clientOrDefault(client *http.Client) *http.Client {
	if client == nil {
		return http.DefaultClient
	}
	return client
}
