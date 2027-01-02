package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samber/do/v2"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/51open-net/stocknest/internal/logging"
	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/pkg/db"
)

// failingStockDAO fails every read and write with the same error.
type failingStockDAO struct{ err error }

func (d *failingStockDAO) Count(context.Context, *model.StockFilter, ...db.Option) (int64, error) {
	return 0, d.err
}

func (d *failingStockDAO) FindOne(context.Context, *model.StockFilter, ...db.Option) (*model.Stock, error) {
	return nil, d.err
}

func (d *failingStockDAO) Find(context.Context, *model.StockFilter, ...db.Option) ([]*model.Stock, error) {
	return nil, d.err
}

func (d *failingStockDAO) Create(context.Context, *model.Stock, ...db.Option) error {
	return d.err
}

func (d *failingStockDAO) Update(context.Context, *model.StockFilter, map[string]any) (int64, error) {
	return 0, d.err
}

func (d *failingStockDAO) Delete(context.Context, *model.StockFilter) (int64, error) {
	return 0, d.err
}

func TestServiceRecordsDatabaseFailures(t *testing.T) {
	for _, tc := range []struct {
		name string
		call func(*Service) error
		want []string
	}{
		{
			name: "list stocks",
			call: func(s *Service) error {
				_, _, err := s.ListStocks(t.Context(), &model.ListStocksRequest{SortBy: "symbol"})
				return err
			},
			want: []string{"list stocks failed", "database is down", "sort_by"},
		},
		{
			name: "delete stock",
			call: func(s *Service) error {
				return s.DeleteStock(t.Context(), "SH.600519")
			},
			want: []string{"delete stock failed", "database is down", "SH.600519"},
		},
		{
			name: "update collection",
			call: func(s *Service) error {
				_, err := s.SetStockCollection(t.Context(), "SH.600519", true)
				return err
			},
			want: []string{"update stock collection failed", "database is down", "SH.600519"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			s := &Service{
				stocks: &failingStockDAO{err: errors.New("database is down")},
				logger: slog.New(slog.NewJSONHandler(&buf, nil)),
			}
			err := tc.call(s)
			if err == nil {
				t.Fatal("error = nil, want the database failure")
			}
			if !logging.IsLogged(err) {
				t.Fatal("IsLogged() = false, want the failure to be recorded")
			}
			record := buf.String()
			for _, want := range tc.want {
				if !strings.Contains(record, want) {
					t.Fatalf("log record %q misses %q", record, want)
				}
			}
		})
	}
}

// emptyStockDAO answers every read with no rows.
type emptyStockDAO struct{}

func (emptyStockDAO) Count(context.Context, *model.StockFilter, ...db.Option) (int64, error) {
	return 0, nil
}

func (emptyStockDAO) FindOne(context.Context, *model.StockFilter, ...db.Option) (*model.Stock, error) {
	return nil, nil
}

func (emptyStockDAO) Find(context.Context, *model.StockFilter, ...db.Option) ([]*model.Stock, error) {
	return nil, nil
}

func (emptyStockDAO) Create(context.Context, *model.Stock, ...db.Option) error { return nil }

func (emptyStockDAO) Update(context.Context, *model.StockFilter, map[string]any) (int64, error) {
	return 0, nil
}

func (emptyStockDAO) Delete(context.Context, *model.StockFilter) (int64, error) { return 0, nil }

func TestProviderFailuresKeepTheModuleError(t *testing.T) {
	var buf bytes.Buffer
	s := &Service{
		stocks: emptyStockDAO{},
		client: &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("network is down")
		})},
		logger: slog.New(slog.NewJSONHandler(&buf, nil)),
	}
	_, err := s.PreviewStock(t.Context(), "SH.600519")
	if err == nil {
		t.Fatal("PreviewStock() error = nil, want the provider failure")
	}
	if !errors.Is(err, market.ErrUnavailable) {
		t.Fatalf("PreviewStock() error = %v, want %v", err, market.ErrUnavailable)
	}
	if !logging.IsLogged(err) {
		t.Fatal("IsLogged() = false, want the failure to be recorded")
	}
	if !strings.Contains(buf.String(), "fetch quotes failed") {
		t.Fatalf("log record = %q", buf.String())
	}
}

func TestQuoteFailuresRecordTheCause(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"no row", `v_sh600000="1~2~3";`, "quote row missing"},
		{"unreadable row", `v_sh600519="a~b~c";`, "quote row unreadable"},
		{"truncated row", `v_sh600519="a~b`, "quote row truncated"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			s := &Service{
				client: &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
				})},
				logger: slog.New(slog.NewJSONHandler(&buf, nil)),
			}
			_, err := s.fetchQuote(t.Context(), "SH.600519")
			if err == nil {
				t.Fatal("error = nil, want the quote failure")
			}
			if !errors.Is(err, market.ErrUnavailable) {
				t.Fatalf("error = %v, want %v", err, market.ErrUnavailable)
			}
			if !logging.IsLogged(err) {
				t.Fatal("the failure was not recorded")
			}
			record := buf.String()
			for _, want := range []string{tc.want, `"symbol":"SH.600519"`} {
				if !strings.Contains(record, want) {
					t.Fatalf("logs miss %q: %s", want, record)
				}
			}
		})
	}
}

func TestServiceKeepsBusinessErrorsUnrecorded(t *testing.T) {
	var buf bytes.Buffer
	s := &Service{
		stocks: &failingStockDAO{err: errors.New("database is down")},
		logger: slog.New(slog.NewJSONHandler(&buf, nil)),
	}
	err := s.DeleteStock(t.Context(), "not-a-symbol")
	if !errors.Is(err, market.ErrSymbol) {
		t.Fatalf("DeleteStock() error = %v, want %v", err, market.ErrSymbol)
	}
	if logging.IsLogged(err) {
		t.Fatal("IsLogged() = true, want a business error to stay unrecorded")
	}
	if buf.Len() != 0 {
		t.Fatalf("log record = %q, want no record for a business error", buf.String())
	}
}

func TestServiceWritesToTheInjectedLogger(t *testing.T) {
	conn, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "market.db")))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	i := do.New()
	t.Cleanup(func() { i.Shutdown() })
	do.ProvideValue(i, conn)
	do.ProvideValue(i, logger)
	do.Provide(i, New)
	svc, err := do.Invoke[market.Service](i)
	if err != nil {
		t.Fatal(err)
	}
	svc.(*Service).log(t.Context()).ErrorContext(t.Context(), "probe", "error", errors.New("boom"))
	record := buf.String()
	if !strings.Contains(record, "probe") || !strings.Contains(record, `"module":"market"`) {
		t.Fatalf("log record = %q", record)
	}
}
