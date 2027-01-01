package middleware

import (
	"log/slog"
	"net/http"
)

// Wrap applies the shared HTTP middleware to a handler. The request logger
// runs outside the panic recovery, so a recovered panic keeps the request
// identifier and reports the status the client received.
func Wrap(logger *slog.Logger, next http.Handler) http.Handler {
	return requestLogger(logger, securityHeaders(recoverPanic(logger, next)))
}
