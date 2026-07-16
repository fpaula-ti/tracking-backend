package middleware

import (
	"net/http"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// OTelHTTP instruments HTTP requests with OpenTelemetry spans (W3C traceparent).
// Must run after CorrelationID and before RequestLogger.
func OTelHTTP() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return otelhttp.NewHandler(
			http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				span := trace.SpanFromContext(r.Context())
				if span.IsRecording() {
					if id := CorrelationIDFromContext(r.Context()); id != "" {
						span.SetAttributes(attribute.String("correlation_id", id))
					}
				}
				next.ServeHTTP(w, r)
			}),
			"http",
			otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string {
				return r.Method + " " + r.URL.Path
			}),
		)
	}
}
