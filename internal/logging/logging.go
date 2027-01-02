// Package logging records failures raised by the service layer. It marks every
// recorded error so that a higher layer can tell whether the failure was
// already written to the log and avoid recording it a second time.
package logging

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
)

// Error records err at error level and returns an error that marks the failure
// as recorded. The returned error keeps errors.Is and errors.As working, so
// callers still match the sentinel errors of their module.
//
// A failure that another layer already recorded keeps its first record: the
// layer that knows the cause writes it, and the layers above only pass it on.
func Error(ctx context.Context, logger *slog.Logger, message string, err error, attrs ...any) error {
	if err == nil {
		return nil
	}
	if IsLogged(err) {
		return err
	}
	resolve(logger).ErrorContext(ctx, message, append([]any{"error", err}, attrs...)...)
	return &recorded{err: err}
}

// Record writes err at error level without changing the error the caller
// returns. It suits failures that a caller reports as a business error. A
// failure that another layer already recorded is not written again.
func Record(ctx context.Context, logger *slog.Logger, message string, err error, attrs ...any) {
	if err == nil || IsLogged(err) {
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

// RequestInfo carries the identifiers that one request shares between the
// HTTP layer, the transport layer and the services. The transport layer fills
// in the account identifier once the session is known.
type RequestInfo struct {
	RequestID string
	userID    atomic.Int64
}

// UserID returns the account identifier recorded for the request.
func (i *RequestInfo) UserID() int64 { return i.userID.Load() }

// SetUserID records the account identifier for the request.
func (i *RequestInfo) SetUserID(id int64) { i.userID.Store(id) }

// WithInfo returns a context that carries info.
func WithInfo(ctx context.Context, info *RequestInfo) context.Context {
	return context.WithValue(ctx, requestInfoKey, info)
}

// Info returns the request information carried by ctx.
func Info(ctx context.Context) *RequestInfo {
	info, _ := ctx.Value(requestInfoKey).(*RequestInfo)
	return info
}

// ContextAttrs returns the log attributes that ctx carries. It returns no
// attributes outside a request, so a background job logs without them.
func ContextAttrs(ctx context.Context) []any {
	info := Info(ctx)
	if info == nil {
		return nil
	}
	attrs := make([]any, 0, 4)
	if info.RequestID != "" {
		attrs = append(attrs, "request_id", info.RequestID)
	}
	if id := info.UserID(); id != 0 {
		attrs = append(attrs, "user_id", id)
	}
	return attrs
}

// infoKey addresses the request information in a context.
type infoKey struct{}

// requestInfoKey is the context key of the request information.
var requestInfoKey = &infoKey{}
