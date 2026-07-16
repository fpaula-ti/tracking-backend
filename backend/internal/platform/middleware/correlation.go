package middleware

import (
	"net/http"
	"regexp"

	"github.com/google/uuid"
)

const correlationIDHeader = "X-Correlation-ID"

var correlationIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{8,64}$`)

// IsValidCorrelationID reports whether id is an acceptable client-supplied correlation id.
// Accepted: UUID (any canonical form) or [A-Za-z0-9._-]{8,64}.
func IsValidCorrelationID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	if _, err := uuid.Parse(id); err == nil {
		return true
	}
	return correlationIDPattern.MatchString(id)
}

// CorrelationID reads X-Correlation-ID from the request (or generates one when absent/invalid),
// stores it in context, and echoes it on the response header.
// Must run after chimiddleware.RequestID and before RequestLogger.
func CorrelationID() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := r.Header.Get(correlationIDHeader)
			if !IsValidCorrelationID(id) {
				id = uuid.NewString()
			}
			w.Header().Set(correlationIDHeader, id)
			ctx := WithCorrelationID(r.Context(), id)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
