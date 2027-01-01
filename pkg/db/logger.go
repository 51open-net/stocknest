package db

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// NewLogger returns a GORM logger that writes to the structured log. It
// records failed queries and queries that run longer than slow. A slow query
// keeps its statement only when the statement reads, so that a value from a
// write never reaches the log.
func NewLogger(logger *slog.Logger, slow time.Duration) gormlogger.Interface {
	if logger == nil {
		return nil
	}
	return &slogLogger{logger: logger.With("component", "gorm"), slow: slow, level: gormlogger.Warn}
}

// slogLogger writes GORM traces to a structured log.
type slogLogger struct {
	logger *slog.Logger
	slow   time.Duration
	level  gormlogger.LogLevel
}

// LogMode returns a logger that keeps the given level.
func (l *slogLogger) LogMode(level gormlogger.LogLevel) gormlogger.Interface {
	clone := *l
	clone.level = level
	return &clone
}

// Info records a message at info level.
func (l *slogLogger) Info(ctx context.Context, message string, data ...any) {
	if l.level >= gormlogger.Info {
		l.logger.InfoContext(ctx, fmt.Sprintf(message, data...))
	}
}

// Warn records a message at warn level.
func (l *slogLogger) Warn(ctx context.Context, message string, data ...any) {
	if l.level >= gormlogger.Warn {
		l.logger.WarnContext(ctx, fmt.Sprintf(message, data...))
	}
}

// Error records a message at error level.
func (l *slogLogger) Error(ctx context.Context, message string, data ...any) {
	if l.level >= gormlogger.Error {
		l.logger.ErrorContext(ctx, fmt.Sprintf(message, data...))
	}
}

// Trace records one query. A failed query keeps the error, and a slow query
// keeps its statement when the statement only reads.
func (l *slogLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	if l.level <= gormlogger.Silent {
		return
	}
	elapsed := time.Since(begin)
	switch {
	case err != nil && l.level >= gormlogger.Error && !errors.Is(err, gorm.ErrRecordNotFound):
		_, rows := fc()
		l.logger.ErrorContext(ctx, "database query failed", "duration_ms", elapsed.Milliseconds(), "rows", rows, "error", err)
	case l.slow > 0 && elapsed > l.slow && l.level >= gormlogger.Warn:
		statement, rows := fc()
		attrs := []any{"duration_ms", elapsed.Milliseconds(), "rows", rows}
		if reads(statement) {
			attrs = append(attrs, "sql", statement)
		}
		l.logger.WarnContext(ctx, "slow database query", attrs...)
	case l.level >= gormlogger.Info:
		statement, rows := fc()
		l.logger.InfoContext(ctx, "database query", "duration_ms", elapsed.Milliseconds(), "rows", rows, "sql", statement)
	}
}

// reads reports whether a statement only reads, so that its values stay out
// of the log.
func reads(statement string) bool {
	fields := strings.Fields(strings.ToUpper(strings.TrimSpace(statement)))
	return len(fields) > 0 && (fields[0] == "SELECT" || fields[0] == "SHOW")
}
