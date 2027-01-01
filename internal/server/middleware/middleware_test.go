package middleware

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/51open-net/stocknest/internal/logging"
)

func TestWrap(t *testing.T) {
	for _, tt := range []struct {
		name    string
		status  int
		message string
	}{
		{"success", http.StatusNoContent, "request completed"},
		{"panic", http.StatusInternalServerError, "request panic"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var logs strings.Builder
			logger := slog.New(slog.NewTextHandler(&logs, nil))
			handler := Wrap(logger, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tt.name == "panic" {
					panic("internal detail")
				}
				w.WriteHeader(http.StatusNoContent)
			}))
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/test", nil))
			if response.Code != tt.status || strings.Contains(response.Body.String(), "internal detail") {
				t.Fatalf("response = %d %q", response.Code, response.Body.String())
			}
			if !strings.Contains(logs.String(), tt.message) {
				t.Errorf("missing %q in logs: %s", tt.message, logs.String())
			}
			for _, header := range []string{"Content-Security-Policy", "X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy"} {
				if response.Header().Get(header) == "" {
					t.Errorf("missing %s", header)
				}
			}
		})
	}
}

func TestRequestLogCarriesTheRequestIdentifier(t *testing.T) {
	var logs strings.Builder
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	handler := Wrap(logger, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := logging.Info(r.Context())
		if info == nil {
			t.Error("the request context carries no request information")
			return
		}
		info.SetUserID(42)
		w.WriteHeader(http.StatusTeapot)
	}))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/test", nil))

	id := response.Header().Get("X-Request-Id")
	if id == "" {
		t.Fatal("the response carries no request identifier")
	}
	for _, want := range []string{"request_id=" + id, "status=418", "duration_ms", "user_id=42"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("logs miss %q: %s", want, logs.String())
		}
	}
}

func TestRequestLogKeepsAnInboundIdentifier(t *testing.T) {
	var logs strings.Builder
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	handler := Wrap(logger, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/test", nil)
	request.Header.Set("X-Request-Id", "inbound-id")
	handler.ServeHTTP(response, request)

	if got := response.Header().Get("X-Request-Id"); got != "inbound-id" {
		t.Fatalf("request identifier = %q, want %q", got, "inbound-id")
	}
	if !strings.Contains(logs.String(), "request_id=inbound-id") {
		t.Fatalf("logs miss the inbound identifier: %s", logs.String())
	}
}

func TestRequestLogReplacesAnUnusableIdentifier(t *testing.T) {
	var logs strings.Builder
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	handler := Wrap(logger, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/test", nil)
	request.Header.Set("X-Request-Id", strings.Repeat("a", 65))
	handler.ServeHTTP(response, request)

	if got := response.Header().Get("X-Request-Id"); got == "" || got == strings.Repeat("a", 65) {
		t.Fatalf("request identifier = %q, want a generated one", got)
	}
}
