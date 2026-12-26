package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"time"

	"micup.live/server/internal/config"
	"micup.live/server/internal/logging"
)

// NewHTTPServer configures the local and container HTTP server.
func NewHTTPServer(cfg config.Config, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
}

// loggingResponseWriter captures the HTTP status code and bytes written for logging.
type loggingResponseWriter struct {
	http.ResponseWriter
	statusCode   int
	bytesWritten int64
	wroteHeader  bool
}

func (lrw *loggingResponseWriter) WriteHeader(code int) {
	if !lrw.wroteHeader {
		lrw.statusCode = code
		lrw.wroteHeader = true
		lrw.ResponseWriter.WriteHeader(code)
	}
}

func (lrw *loggingResponseWriter) Write(b []byte) (int, error) {
	if !lrw.wroteHeader {
		lrw.WriteHeader(http.StatusOK)
	}
	n, err := lrw.ResponseWriter.Write(b)
	lrw.bytesWritten += int64(n)
	return n, err
}

// loggingMiddleware attaches a request-scoped logger (request_id, method, path)
// to the request context and records one access line per request. Handlers
// retrieve the logger with logging.FromContext(r.Context()).
func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		// Query strings can carry one-time verification and cancellation tokens.
		// Log only the route, never caller-provided query values.
		logger := logging.FromContext(r.Context()).With(
			"request_id", requestID(r.Context()),
			"method", r.Method,
			"path", r.URL.Path,
			"origin_verified", originVerified(r.Context()),
		)
		r = r.WithContext(logging.WithLogger(r.Context(), logger))

		lrw := &loggingResponseWriter{ResponseWriter: w, statusCode: http.StatusOK}
		next.ServeHTTP(lrw, r)

		logRequest(r.Context(), logger, r.URL.Path, lrw.statusCode, time.Since(start), clientIP(r))
	})
}

// logRequest emits the access line: error for 5xx, warn for 4xx, and info
// otherwise (health checks stay quiet unless they fail).
func logRequest(ctx context.Context, logger *slog.Logger, path string, status int, elapsed time.Duration, client string) {
	level := slog.LevelInfo
	switch {
	case status >= http.StatusInternalServerError:
		level = slog.LevelError
	case status >= http.StatusBadRequest:
		level = slog.LevelWarn
	}
	if level == slog.LevelInfo && path == "/healthz" {
		return
	}
	logger.Log(ctx, level, "http request",
		"status", status,
		"duration_ms", float64(elapsed.Microseconds())/1000,
		"client_ip", client,
	)
}

// requestID returns the Lambda invocation ID when running in AWS, or a random
// ID locally so every request log line can still be correlated.
func requestID(ctx context.Context) string {
	if id := logging.LambdaRequestID(ctx); id != "" {
		return id
	}
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "unknown"
	}
	return hex.EncodeToString(buf[:])
}

const (
	corsAllowedMethods = "GET, POST, PUT, PATCH, DELETE, OPTIONS"
	corsAllowedHeaders = "Content-Type, Authorization, If-None-Match, X-Session-ID, X-Friendly-Name, Idempotency-Key, X-Cancel-Token, X-Edit-Token, X-Singer-Device, X-API-Key, X-Deletion-Token"
	corsExposeHeaders  = "X-Queue-Version, ETag, Content-Disposition, RateLimit-Limit, RateLimit-Remaining, Retry-After, X-Deletion-Token, X-Total-Count, X-Next-Offset, X-Next-Cursor"
)

func corsMiddleware(next http.Handler, origins []string) http.Handler {
	allowedOrigins := buildOriginSet(origins)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		isAllowed := applyCORSHeaders(w, origin, allowedOrigins)

		if r.Method == http.MethodOptions {
			writeCORSPreflight(w, isAllowed, origin)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func buildOriginSet(origins []string) map[string]struct{} {
	allowedOrigins := make(map[string]struct{}, len(origins))
	for _, origin := range origins {
		allowedOrigins[origin] = struct{}{}
	}
	return allowedOrigins
}

func applyCORSHeaders(w http.ResponseWriter, origin string, allowedOrigins map[string]struct{}) bool {
	_, wildcard := allowedOrigins["*"]
	// Emit Vary: Origin even when Origin is absent so browser/shared caches do not
	// reuse a same-origin (no-ACAO) response for a cross-origin caller.
	if !wildcard && len(allowedOrigins) > 0 {
		w.Header().Add("Vary", "Origin")
	}

	if wildcard {
		w.Header().Set("Access-Control-Allow-Origin", "*")
	} else if _, allowed := allowedOrigins[origin]; allowed && origin != "" {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Credentials", "true")
	} else {
		return false
	}

	w.Header().Set("Access-Control-Allow-Methods", corsAllowedMethods)
	w.Header().Set("Access-Control-Allow-Headers", corsAllowedHeaders)
	w.Header().Set("Access-Control-Expose-Headers", corsExposeHeaders)
	return true
}

func writeCORSPreflight(w http.ResponseWriter, isAllowed bool, origin string) {
	if !isAllowed && origin != "" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
