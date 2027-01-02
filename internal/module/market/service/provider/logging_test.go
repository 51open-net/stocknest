package provider

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/51open-net/stocknest/internal/logging"
	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
)

type providerTransport func(*http.Request) (*http.Response, error)

func (fn providerTransport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestTencentRecordsTheCauseOfAFailure(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  int
		body    string
		want    string
		records bool
	}{
		{"http status", http.StatusTooManyRequests, "", "minute HTTP status 429", true},
		{"decode", http.StatusOK, "{", "decode minute data", true},
		{"provider code", http.StatusOK, `{"code":3,"data":{}}`, "minute provider code 3", true},
		{"no session", http.StatusOK, `{"code":0,"data":{"sh600519":{"data":[]}}}`, "the response held no session", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&buf, nil))
			client := &http.Client{Transport: providerTransport(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}
			rows, err := NewTencent(client, logger).FetchMinutes(t.Context(), &model.Stock{ID: 7, Symbol: "SH.600519"}, time.Now(), time.Now().Add(time.Minute), 2)
			if err == nil || rows != nil {
				t.Fatalf("rows = %v, err = %v", rows, err)
			}
			if !errors.Is(err, market.ErrUnavailable) {
				t.Fatalf("error = %v, want %v", err, market.ErrUnavailable)
			}
			record := buf.String()
			if !tc.records {
				// A source without data for the symbol is skipped on purpose.
				if record != "" {
					t.Fatalf("logs = %q, want no record", record)
				}
				if logging.IsLogged(err) {
					t.Fatal("the failure was recorded, want no record")
				}
				return
			}
			if !logging.IsLogged(err) {
				t.Fatal("the failure was not recorded")
			}
			for _, want := range []string{tc.want, `"provider":"tencent"`, `"symbol":"SH.600519"`} {
				if !strings.Contains(record, want) {
					t.Fatalf("logs miss %q: %s", want, record)
				}
			}
		})
	}
}

func TestYahooRecordsTheCauseOfAFailure(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	client := &http.Client{Transport: providerTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusForbidden, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	_, err := NewYahoo(client, logger).FetchMinutes(t.Context(), &model.Stock{ID: 7, Symbol: "US.AAPL"}, time.Now(), time.Now().Add(time.Minute), 1)
	if err == nil {
		t.Fatal("error = nil, want the provider failure")
	}
	if !errors.Is(err, market.ErrUnavailable) || !logging.IsLogged(err) {
		t.Fatalf("error = %v", err)
	}
	record := buf.String()
	for _, want := range []string{"minute HTTP status 403", `"provider":"yahoo"`, `"symbol":"US.AAPL"`} {
		if !strings.Contains(record, want) {
			t.Fatalf("logs miss %q: %s", want, record)
		}
	}
}

func TestFutuRecordsMissingCredentialsOnce(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	client := &http.Client{Transport: providerTransport(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("the request should not be sent")
	})}
	futu := NewFutu(client, logger, "", "")
	for range 2 {
		if _, err := futu.FetchMinutes(t.Context(), &model.Stock{ID: 7, Symbol: "US.AAPL"}, time.Now(), time.Now().Add(time.Minute), 1); err == nil {
			t.Fatal("error = nil, want the missing credentials")
		}
	}
	record := buf.String()
	if strings.Count(record, "futu source skipped") != 1 {
		t.Fatalf("the missing credentials were recorded %d times: %s", strings.Count(record, "futu source skipped"), record)
	}
	if !strings.Contains(record, `"provider":"futu"`) {
		t.Fatalf("logs miss the provider: %s", record)
	}
}
