package middleware

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
)

// PlatformActiveTenantFromHeader binds tenant scope for platform_* JWTs that omit
// custom:tenant_id (Cognito) when the SPA sends the active tenant UUID (RN-18.4).
// If the JWT already set a tenant, the header is ignored.
func PlatformActiveTenantFromHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := TenantIDFromContextOK(r.Context()); ok {
			next.ServeHTTP(w, r)
			return
		}
		role := UserRoleFromContext(r.Context())
		if !strings.HasPrefix(role, "platform_") {
			next.ServeHTTP(w, r)
			return
		}
		raw := strings.TrimSpace(r.Header.Get("X-Active-Tenant-ID"))
		if raw == "" {
			// Sem isto, handlers que chamam TenantIDFromContext panificam (500) com Recoverer.
			apierror.BadRequest(w, "X-Active-Tenant-ID is required for platform users", nil)
			return
		}
		tid, err := uuid.Parse(raw)
		if err != nil || tid == uuid.Nil {
			apierror.BadRequest(w, "invalid X-Active-Tenant-ID", nil)
			return
		}
		next.ServeHTTP(w, r.WithContext(WithTenantID(r.Context(), tid)))
	})
}
