package v1

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/51open-net/stocknest/internal/logging"
	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/user"
)

func TestLogFailureRecordsOnlyUnrecordedFailures(t *testing.T) {
	recorded := logging.Error(t.Context(), slog.New(slog.DiscardHandler), "already recorded", errors.New("boom"))
	for _, tc := range []struct {
		name    string
		err     error
		records bool
	}{
		{"unknown failure", errors.New("boom"), true},
		{"already recorded", recorded, false},
		{"invalid symbol", market.ErrSymbol, false},
		{"invalid credentials", user.ErrInvalidCredentials, false},
		{"invalid session", user.ErrInvalidSession, false},
		{"no failure", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&buf, nil))
			logFailure(t.Context(), logger, tc.err, "ListStocks")
			if got := strings.Contains(buf.String(), "request failed"); got != tc.records {
				t.Fatalf("recorded = %v, want %v: %s", got, tc.records, buf.String())
			}
		})
	}
}

func TestLogFailureCarriesTheRequest(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	info := &logging.RequestInfo{RequestID: "request-1"}
	info.SetUserID(7)
	ctx := logging.WithInfo(t.Context(), info)
	logFailure(ctx, logger, errors.New("boom"), "ListStocks")

	record := buf.String()
	for _, want := range []string{`"request_id":"request-1"`, `"user_id":7`, `"method":"ListStocks"`} {
		if !strings.Contains(record, want) {
			t.Fatalf("logs miss %q: %s", want, record)
		}
	}
}

func TestContextAttrsCarryTheRequest(t *testing.T) {
	info := &logging.RequestInfo{RequestID: "request-1"}
	info.SetUserID(7)
	ctx := logging.WithInfo(context.Background(), info)
	attrs := logging.ContextAttrs(ctx)
	joined := strings.TrimSpace(strings.Join(strings.Fields(fmt.Sprint(attrs)), " "))
	if !strings.Contains(joined, "request_id") || !strings.Contains(joined, "request-1") {
		t.Fatalf("attributes = %v", attrs)
	}
	if !strings.Contains(joined, "user_id") || !strings.Contains(joined, "7") {
		t.Fatalf("attributes = %v", attrs)
	}
	if attrs := logging.ContextAttrs(context.Background()); attrs != nil {
		t.Fatalf("attributes = %v, want none outside a request", attrs)
	}
}
