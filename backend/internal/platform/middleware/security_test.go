package middleware

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newOKHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
}

func TestSecurityHeaders_AlwaysSet(t *testing.T) {
	h := SecurityHeaders()(newOKHandler())

	req := httptest.NewRequest(http.MethodGet, "http://example.com/any", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	cases := map[string]string{
		hdrContentTypeOpts:   "nosniff",
		hdrFrameOptions:      "DENY",
		hdrXSSProtection:     "0",
		hdrReferrerPolicy:    "strict-origin-when-cross-origin",
		hdrPermissionsPolicy: "geolocation=(), camera=(), microphone=()",
	}
	for header, want := range cases {
		if got := rec.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	if got := rec.Header().Get(hdrCSP); got == "" {
		t.Error("CSP header missing")
	}
}

func TestSecurityHeaders_HSTSOnlyOverHTTPS(t *testing.T) {
	t.Run("plain http: no HSTS", func(t *testing.T) {
		h := SecurityHeaders()(newOKHandler())
		req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if got := rec.Header().Get(hdrHSTS); got != "" {
			t.Errorf("HSTS should not be set on plain http; got %q", got)
		}
	})

	t.Run("TLS: HSTS set", func(t *testing.T) {
		h := SecurityHeaders()(newOKHandler())
		req := httptest.NewRequest(http.MethodGet, "https://example.com/", nil)
		req.TLS = &tls.ConnectionState{}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if got := rec.Header().Get(hdrHSTS); got == "" {
			t.Error("HSTS should be set when TLS is present")
		}
	})

	t.Run("X-Forwarded-Proto=https: HSTS set", func(t *testing.T) {
		h := SecurityHeaders()(newOKHandler())
		req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
		req.Header.Set("X-Forwarded-Proto", "https")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if got := rec.Header().Get(hdrHSTS); got == "" {
			t.Error("HSTS should be set when X-Forwarded-Proto=https")
		}
	})
}
