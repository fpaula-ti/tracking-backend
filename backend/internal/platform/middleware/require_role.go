package middleware

import (
	"net/http"

	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
)

// RequireAnyRole allows the handler when UserRoleFromContext matches one of the allowed roles exactly.
func RequireAnyRole(allowed ...string) func(http.Handler) http.Handler {
	lookup := make(map[string]struct{}, len(allowed))
	for _, r := range allowed {
		lookup[r] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role := UserRoleFromContext(r.Context())
			if _, ok := lookup[role]; !ok {
				apierror.Forbidden(w, "role not allowed for this operation")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
