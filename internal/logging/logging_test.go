package logging

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

var errSentinel = errors.New("sentinel failure")

func TestErrorMarksTheFailureAndKeepsTheChain(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"plain", errors.New("boom")},
		{"wrapped", errors.New("outer: " + errSentinel.Error())},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&buf, nil))
			got := Error(t.Context(), logger, "operation failed", tc.err, "symbol", "SH.600519")
			if got == nil {
				t.Fatal("Error() returned nil")
			}
			if !IsLogged(got) {
				t.Fatal("IsLogged() = false, want true")
			}
			if !strings.Contains(buf.String(), `"error"`) {
				t.Fatalf("log record misses the error field: %s", buf.String())
			}
			if !strings.Contains(buf.String(), "SH.600519") {
				t.Fatalf("log record misses the symbol field: %s", buf.String())
			}
		})
	}
}

func TestErrorKeepsSentinelMatching(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	got := Error(t.Context(), logger, "operation failed", errSentinel)
	if !errors.Is(got, errSentinel) {
		t.Fatalf("errors.Is(%v, errSentinel) = false", got)
	}
	if got.Error() != errSentinel.Error() {
		t.Fatalf("Error() = %q, want %q", got.Error(), errSentinel.Error())
	}
}

func TestIsLoggedIgnoresUnrecordedErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"nil", nil},
		{"plain", errors.New("boom")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if IsLogged(tc.err) {
				t.Fatal("IsLogged() = true, want false")
			}
		})
	}
}

func TestRecordWritesWithoutChangingTheError(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	Record(t.Context(), logger, "operation failed", errSentinel, "stage", "lookup")
	if !strings.Contains(buf.String(), "operation failed") {
		t.Fatalf("log record misses the message: %s", buf.String())
	}
	if IsLogged(errSentinel) {
		t.Fatal("Record() marked the error as recorded")
	}
}

func TestNilLoggerFallsBackToTheDefault(t *testing.T) {
	if got := Error(t.Context(), nil, "operation failed", errSentinel); got == nil || !IsLogged(got) {
		t.Fatalf("Error() = %v, want a recorded error", got)
	}
	if got := Discard(); got == nil {
		t.Fatal("Discard() = nil")
	}
}
