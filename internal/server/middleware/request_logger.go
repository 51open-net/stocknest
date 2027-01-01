package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/51open-net/stocknest/internal/logging"
)

// requestIDHeader carries the identifier that links the logs of one request.
const requestIDHeader = "X-Request-Id"

func requestLogger(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startedAt := time.Now()
		info := &logging.RequestInfo{RequestID: requestID(r.Header.Get(requestIDHeader))}
		ctx := logging.WithInfo(r.Context(), info)
		w.Header().Set(requestIDHeader, info.RequestID)
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r.WithContext(ctx))
		logger.InfoContext(ctx, "request completed",
			"method", r.Method,
			"path", r.URL.Path,
			"status", recorder.status,
			"duration_ms", time.Since(startedAt).Milliseconds(),
			"request_id", info.RequestID,
			"user_id", info.UserID(),
		)
	})
}

// requestID keeps an inbound identifier and generates one when it is missing
// or unusable.
func requestID(inbound string) string {
	inbound = strings.TrimSpace(inbound)
	if inbound != "" && len(inbound) <= 64 && !strings.ContainsAny(inbound, "\r\n") {
		return inbound
	}
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err != nil {
		return ""
	}
	return hex.EncodeToString(buffer)
}

// statusRecorder remembers the status code that the handler wrote.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	return r.ResponseWriter.Write(b)
}
