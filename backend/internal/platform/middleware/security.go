package middleware

import "net/http"

// Security headers mandated by docs/10-seguranca.md §8.
const (
	hdrHSTS              = "Strict-Transport-Security"
	hdrContentTypeOpts   = "X-Content-Type-Options"
	hdrFrameOptions      = "X-Frame-Options"
	hdrXSSProtection     = "X-XSS-Protection"
	hdrReferrerPolicy    = "Referrer-Policy"
	hdrPermissionsPolicy = "Permissions-Policy"
	hdrCSP               = "Content-Security-Policy"
)

// defaultCSP follows docs/10-seguranca.md §8.2.
const defaultCSP = "default-src 'self'; " +
	"script-src 'self'; " +
	"style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: https://*.googleapis.com https://*.gstatic.com; " +
	"connect-src 'self' https://api.tracking.example.com https://cognito-idp.*.amazonaws.com; " +
	"frame-ancestors 'none'"

// SecurityHeaders sets HTTP response headers required by docs/10-seguranca.md §8.
// HSTS is only emitted when the request is served over TLS or forwarded as HTTPS,
// to avoid polluting local dev clients with a max-age directive they cannot honor.
func SecurityHeaders() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set(hdrContentTypeOpts, "nosniff")
			h.Set(hdrFrameOptions, "DENY")
			h.Set(hdrXSSProtection, "0")
			h.Set(hdrReferrerPolicy, "strict-origin-when-cross-origin")
			h.Set(hdrPermissionsPolicy, "geolocation=(), camera=(), microphone=()")
			h.Set(hdrCSP, defaultCSP)
			if isHTTPS(r) {
				h.Set(hdrHSTS, "max-age=31536000; includeSubDomains")
			}
			next.ServeHTTP(w, r)
		})
	}
}

func isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	if p := r.Header.Get("X-Forwarded-Proto"); p == "https" {
		return true
	}
	return false
}
