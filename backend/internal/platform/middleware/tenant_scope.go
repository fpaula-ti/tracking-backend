package middleware

import (
	"net/http"
	"strings"

	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
)

// RequireTenantScope rejects platform-scope users from tenant business APIs.
//
// Policy: platform_* can manage tenants and provision the first tenant_admin,
// but must not access tenant business data (clients, contracts, fleet, routes, etc.).
// Defense-in-depth: even if RBAC permissions drift, these routes remain blocked.
func RequireTenantScope(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		role := UserRoleFromContext(r.Context())
		if strings.HasPrefix(role, "platform_") {
			apierror.Forbidden(w, "platform scope not allowed for tenant business APIs")
			return
		}
		if _, ok := TenantIDFromContextOK(r.Context()); !ok {
			apierror.Forbidden(w, "tenant scope required")
			return
		}
		next.ServeHTTP(w, r)
	})
}
