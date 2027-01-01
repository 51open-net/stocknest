package db

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestLoggerRecordsFailedQueries(t *testing.T) {
	var buf bytes.Buffer
	logger := NewLogger(slog.New(slog.NewJSONHandler(&buf, nil)), 0)
	if logger == nil {
		t.Fatal("NewLogger() = nil")
	}
	logger.Trace(t.Context(), time.Now(), func() (string, int64) {
		return "SELECT token FROM users", 1
	}, errors.New("connection lost"))

	record := buf.String()
	if !strings.Contains(record, "database query failed") {
		t.Fatalf("logs miss the failure: %s", record)
	}
	if strings.Contains(record, "SELECT") {
		t.Fatalf("the statement of a failed query reached the log: %s", record)
	}
}

func TestLoggerRecordsSlowQueries(t *testing.T) {
	var buf bytes.Buffer
	logger := NewLogger(slog.New(slog.NewJSONHandler(&buf, nil)), time.Nanosecond)
	logger.Trace(t.Context(), time.Now().Add(-time.Second), func() (string, int64) {
		return "SELECT * FROM market_stocks", 3
	}, nil)

	record := buf.String()
	if !strings.Contains(record, "slow database query") || !strings.Contains(record, "SELECT * FROM market_stocks") {
		t.Fatalf("logs miss the slow query: %s", record)
	}
}

func TestLoggerKeepsWriteStatementsOutOfTheLog(t *testing.T) {
	var buf bytes.Buffer
	logger := NewLogger(slog.New(slog.NewJSONHandler(&buf, nil)), time.Nanosecond)
	logger.Trace(t.Context(), time.Now().Add(-time.Second), func() (string, int64) {
		return "INSERT INTO sessions VALUES ('token')", 1
	}, nil)

	record := buf.String()
	if !strings.Contains(record, "slow database query") {
		t.Fatalf("logs miss the slow query: %s", record)
	}
	if strings.Contains(record, "INSERT") {
		t.Fatalf("the statement of a write reached the log: %s", record)
	}
}

func TestNewLoggerWithoutALogger(t *testing.T) {
	if logger := NewLogger(nil, time.Second); logger != nil {
		t.Fatal("NewLogger() kept a logger without one")
	}
}
