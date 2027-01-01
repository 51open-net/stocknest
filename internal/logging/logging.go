// Package logging records failures raised by the service layer. It marks every
// recorded error so that a higher layer can tell whether the failure was
// already written to the log and avoid recording it a second time.
package logging

import (
	"context"
	"errors"
	"log/slog"
)

// Error records err at error level and returns an error that marks the failure
// as recorded. The returned error keeps errors.Is and errors.As working, so
// callers still match the sentinel errors of their module.
func Error(ctx context.Context, logger *slog.Logger, message string, err error, attrs ...any) error {
	if err == nil {
		return nil
	}
	resolve(logger).ErrorContext(ctx, message, append([]any{"error", err}, attrs...)...)
	return &recorded{err: err}
}

// Record writes err at error level without changing the error the caller
// returns. It suits failures that a caller reports as a business error.
func Record(ctx context.Context, logger *slog.Logger, message string, err error, attrs ...any) {
	if err == nil {
		return
	}
	resolve(logger).ErrorContext(ctx, message, append([]any{"error", err}, attrs...)...)
}

// Warn writes a message at warn level.
func Warn(ctx context.Context, logger *slog.Logger, message string, attrs ...any) {
	resolve(logger).WarnContext(ctx, message, attrs...)
}

// IsLogged reports whether err was already recorded by Error or Record.
func IsLogged(err error) bool {
	var target *recorded
	return errors.As(err, &target)
}

// Discard returns a logger that drops every record. It serves tests that do
// not assert on log output.
func Discard() *slog.Logger { return slog.New(slog.DiscardHandler) }

// recorded marks an error that a logger already wrote.
type recorded struct{ err error }

func (r *recorded) Error() string { return r.err.Error() }
func (r *recorded) Unwrap() error { return r.err }

// resolve returns logger, or the default logger when it is missing.
func resolve(logger *slog.Logger) *slog.Logger {
	if logger == nil {
		return slog.Default()
	}
	return logger
}
