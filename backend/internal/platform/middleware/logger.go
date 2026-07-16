package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"go.opentelemetry.io/otel/trace"
)

type loggerCtxKey struct{}

// WithLogger stores the request-scoped slog.Logger in the context (B5).
func WithLogger(ctx context.Context, l *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerCtxKey{}, l)
}

// High-frequency routes omitted from access logs (GPS/polling).
var silentAccessPaths = []string{
	"/api/v1/drivers/me/telemetry/batches",
	"/api/v1/monitoring/live-stream",
	"/api/v1/passengers/me/route-status",
}

func isSilentAccessPath(path string) bool {
	for _, p := range silentAccessPaths {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

func accessLogLevel(status int) slog.Level {
	switch {
	case status >= 500:
		return slog.LevelError
	case status >= 400:
		return slog.LevelWarn
	default:
		return slog.LevelInfo
	}
}

// LoggerFromContext returns the logger injected by RequestLogger, or slog.Default() if absent.
func LoggerFromContext(ctx context.Context) *slog.Logger {
	if v, ok := ctx.Value(loggerCtxKey{}).(*slog.Logger); ok && v != nil {
		return v
	}
	return slog.Default()
}

// RequestLogger attaches a per-request logger (request_id from chi RequestID, UUID fallback)
// and emits one structured access line after the handler returns (B5).
// Must run after chimiddleware.RequestID, CorrelationID (and RealIP if remote_ip should reflect proxies).
func RequestLogger(base *slog.Logger) func(http.Handler) http.Handler {
	if base == nil {
		base = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reqID := chimiddleware.GetReqID(r.Context())
			if reqID == "" {
				reqID = uuid.New().String()
			}
			correlationID := CorrelationIDFromContext(r.Context())
			if correlationID == "" {
				correlationID = reqID
			}

			child := base.With(slog.String("request_id", reqID))
			ctx := WithLogger(r.Context(), child)
			r = r.WithContext(ctx)

			ww := chimiddleware.NewWrapResponseWriter(w, r.ProtoMajor)
			start := time.Now()
			next.ServeHTTP(ww, r)

			status := ww.Status()
			if status == 0 {
				status = http.StatusOK
			}
			if isSilentAccessPath(r.URL.Path) {
				return
			}

			attrs := []slog.Attr{
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", status),
				slog.Int64("latency_ms", time.Since(start).Milliseconds()),
				slog.String("remote_ip", r.RemoteAddr),
				slog.String("user_agent", r.UserAgent()),
				slog.String("request_id", reqID),
				slog.String("correlation_id", correlationID),
			}
			if tid, ok := TenantIDFromContextOK(r.Context()); ok {
				attrs = append(attrs, slog.String("tenant_id", tid.String()))
			}
			if uid, ok := UserIDFromContextOK(r.Context()); ok {
				attrs = append(attrs, slog.String("user_id", uid.String()))
			}

			attrs = append(attrs,
				slog.String("event", "http.request.completed"),
				slog.String("service", "api"),
				slog.String("module", "platform"),
			)
			if sc := trace.SpanContextFromContext(r.Context()); sc.IsValid() {
				attrs = append(attrs,
					slog.String("trace_id", sc.TraceID().String()),
					slog.String("span_id", sc.SpanID().String()),
				)
			}
			child.LogAttrs(r.Context(), accessLogLevel(status), "request completed", attrs...)
		})
	}
}

