package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

func TestCorrelationID_PreservesValidClientHeader(t *testing.T) {
	const want = "a1b2c3d4-e5f6-7890-abcd-ef1234567890"
	var gotCtx string
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCtx = CorrelationIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})
	h := CorrelationID()(inner)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(correlationIDHeader, want)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if gotCtx != want {
		t.Fatalf("context correlation_id=%q want %q", gotCtx, want)
	}
	if got := rec.Header().Get(correlationIDHeader); got != want {
		t.Fatalf("response header=%q want %q", got, want)
	}
}

func TestCorrelationID_GeneratesWhenAbsent(t *testing.T) {
	var gotCtx string
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCtx = CorrelationIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})
	h := CorrelationID()(inner)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if gotCtx == "" {
		t.Fatal("expected generated correlation_id in context")
	}
	if _, err := uuid.Parse(gotCtx); err != nil {
		t.Fatalf("generated id is not a UUID: %q err=%v", gotCtx, err)
	}
	if got := rec.Header().Get(correlationIDHeader); got != gotCtx {
		t.Fatalf("response header=%q context=%q", got, gotCtx)
	}
}

func TestCorrelationID_RegeneratesWhenInvalid(t *testing.T) {
	const invalid = "bad!!!"
	var gotCtx string
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCtx = CorrelationIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})
	h := CorrelationID()(inner)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(correlationIDHeader, invalid)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if gotCtx == invalid {
		t.Fatalf("invalid header should be replaced, got %q", gotCtx)
	}
	if _, err := uuid.Parse(gotCtx); err != nil {
		t.Fatalf("regenerated id is not a UUID: %q err=%v", gotCtx, err)
	}
	if got := rec.Header().Get(correlationIDHeader); got != gotCtx {
		t.Fatalf("response header=%q context=%q", got, gotCtx)
	}
}

func TestIsValidCorrelationID(t *testing.T) {
	tests := []struct {
		id   string
		want bool
	}{
		{"", false},
		{"short", false},
		{"valid-id-01", true},
		{"a1b2c3d4-e5f6-7890-abcd-ef1234567890", true},
		{"bad!!!", false},
		{string(make([]byte, 65)), false},
	}
	for _, tc := range tests {
		if got := IsValidCorrelationID(tc.id); got != tc.want {
			t.Errorf("IsValidCorrelationID(%q)=%v want %v", tc.id, got, tc.want)
		}
	}
}
