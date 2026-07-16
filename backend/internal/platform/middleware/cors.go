package middleware

import (
	"net/http"
	"strings"
)

// CORS policy constants (docs/10-seguranca.md §8.3).
const (
	corsAllowedMethods = "GET, POST, PUT, PATCH, DELETE, OPTIONS"
	// X-Active-Tenant-ID: RN-18.4 (utilizador platform_* + tenant ativo no SPA)
	corsAllowedHeaders = "Authorization, Content-Type, Cookie, X-Request-ID, X-Correlation-ID, X-Client-Version, X-Active-Tenant-ID"
	corsExposedHeaders = "X-Request-ID, X-Correlation-ID"
	corsMaxAge         = "300"
)

// CORS returns a middleware enforcing the project's CORS policy.
//
// The origin allowlist is explicit: a request is only allowed if its Origin
// header is present in allowedOrigins. Wildcards (e.g. "http://localhost:*")
// are not expanded; list each origin fully. The wildcard "*" is supported but
// should never be used in production — Config.parseAllowedOrigins enforces this.
//
// Requests with no Origin header are passed through untouched (same-origin or
// non-browser clients do not need CORS handling).
func CORS(allowedOrigins []string) func(http.Handler) http.Handler {
	allowAll := false
	set := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		if o == "*" {
			allowAll = true
			continue
		}
		set[strings.ToLower(o)] = struct{}{}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin == "" {
				next.ServeHTTP(w, r)
				return
			}

			allowed := allowAll
			if !allowed {
				_, allowed = set[strings.ToLower(origin)]
			}

			if !allowed {
				if r.Method == http.MethodOptions {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				next.ServeHTTP(w, r)
				return
			}

			h := w.Header()
			if allowAll {
				h.Set("Access-Control-Allow-Origin", "*")
			} else {
				h.Set("Access-Control-Allow-Origin", origin)
				h.Add("Vary", "Origin")
				h.Set("Access-Control-Allow-Credentials", "true")
			}
			h.Set("Access-Control-Expose-Headers", corsExposedHeaders)

			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				h.Set("Access-Control-Allow-Methods", corsAllowedMethods)
				h.Set("Access-Control-Allow-Headers", corsAllowedHeaders)
				h.Set("Access-Control-Max-Age", corsMaxAge)
				h.Add("Vary", "Access-Control-Request-Method")
				h.Add("Vary", "Access-Control-Request-Headers")
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
