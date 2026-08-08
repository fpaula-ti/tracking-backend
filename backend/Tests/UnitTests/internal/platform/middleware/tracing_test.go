package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	chimiddleware "github.com/go-chi/chi/v5/middleware"

	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

func TestOTelHTTP_PropagatesCorrelationAndCompletes(t *testing.T) {
	const want = "otel-corr-id-01"
	var gotCtx string
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCtx = platformmw.CorrelationIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})
	h := chimiddleware.RequestID(
		platformmw.CorrelationID()(
			platformmw.OTelHTTP()(inner),
		),
	)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set("X-Correlation-ID", want)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	if gotCtx != want {
		t.Fatalf("context correlation_id=%q want %q", gotCtx, want)
	}
	if got := rec.Header().Get("X-Correlation-ID"); got != want {
		t.Fatalf("response header=%q want %q", got, want)
	}
}
