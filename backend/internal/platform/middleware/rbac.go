package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
)

// PermissionCache provides the set of atomic permissions for a given role.
// The in-memory implementation loads from DB at startup; alternative adapters
// can be wired in later without changing callers.
type PermissionCache interface {
	GetPermissions(ctx context.Context, role string) ([]string, error)
	// HasPermission reports whether the role grants the atomic permission code (RN-02.8).
	HasPermission(ctx context.Context, role, permissionCode string) (bool, error)
}

// RequirePermission returns a middleware that checks whether the authenticated
// user's role has the specified atomic permission (RN-02.8).
// Must be applied after JWT middleware so the role is present in the context.
func RequirePermission(perm string, cache PermissionCache) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role := UserRoleFromContext(r.Context())
			if role == "" {
				apierror.Unauthorized(w, "authorization required")
				return
			}

			ok, err := cache.HasPermission(r.Context(), role, perm)
			if err != nil {
				apierror.InternalServerError(w)
				return
			}

			if !ok {
				apierror.Forbidden(w, "insufficient permissions")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// RequirePlatformScope rejects any caller whose role does not start with
// `platform_`. Use it on routes that are inherently cross-tenant (e.g. list
// all tenants, create a new tenant) so tenant-scoped admins cannot enumerate
// or touch unrelated tenants.
func RequirePlatformScope(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		role := UserRoleFromContext(r.Context())
		if role == "" {
			apierror.Unauthorized(w, "authorization required")
			return
		}
		if !strings.HasPrefix(role, "platform_") {
			apierror.Forbidden(w, "platform scope required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireOwnTenantOrPlatform enforces that the caller either has a platform_*
// role (cross-tenant scope) or is acting on its own tenant_id. The tenant ID
// is read from the `{id}` path parameter via chi.URLParam, consistent with
// /api/v1/tenants/{id}. RN-01.1 guarantees a tenant_admin cannot poke at
// other tenants.
func RequireOwnTenantOrPlatform(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		role := UserRoleFromContext(r.Context())
		if role == "" {
			apierror.Unauthorized(w, "authorization required")
			return
		}

		if strings.HasPrefix(role, "platform_") {
			next.ServeHTTP(w, r)
			return
		}

		ctxTenant, ok := TenantIDFromContextOK(r.Context())
		if !ok {
			apierror.Forbidden(w, "tenant scope required")
			return
		}

		pathTenant, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			apierror.BadRequest(w, "invalid UUID in path", nil)
			return
		}

		if pathTenant != ctxTenant {
			apierror.Forbidden(w, "cross-tenant access denied")
			return
		}

		next.ServeHTTP(w, r)
	})
}
