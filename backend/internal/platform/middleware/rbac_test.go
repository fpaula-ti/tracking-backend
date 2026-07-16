package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// stubPermCache returns the configured permission list for any role.
type stubPermCache struct {
	perms map[string][]string
}

func (s stubPermCache) GetPermissions(_ context.Context, role string) ([]string, error) {
	return s.perms[role], nil
}

func (s stubPermCache) HasPermission(_ context.Context, role, perm string) (bool, error) {
	ps := s.perms[role]
	return slices.Contains(ps, perm), nil
}

func okHandler(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }

func TestRequirePlatformScope_Allows(t *testing.T) {
	h := RequirePlatformScope(http.HandlerFunc(okHandler))
	req := httptest.NewRequest(http.MethodGet, "/", nil).
		WithContext(WithUserRole(context.Background(), "platform_admin"))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestRequirePlatformScope_BlocksTenantScope(t *testing.T) {
	h := RequirePlatformScope(http.HandlerFunc(okHandler))
	req := httptest.NewRequest(http.MethodGet, "/", nil).
		WithContext(WithUserRole(context.Background(), "tenant_admin"))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rr.Code)
	}
}

func TestRequirePlatformScope_RejectsMissingRole(t *testing.T) {
	h := RequirePlatformScope(http.HandlerFunc(okHandler))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
}

// Wrapper that routes "/t/{id}" so chi can populate the URL param the
// ownership middleware reads.
func ownershipRouter() chi.Router {
	r := chi.NewRouter()
	r.With(RequireOwnTenantOrPlatform).Get("/t/{id}", okHandler)
	return r
}

func TestRequireOwnTenantOrPlatform_PlatformBypassesOwnershipCheck(t *testing.T) {
	r := ownershipRouter()
	req := httptest.NewRequest(http.MethodGet, "/t/"+uuid.New().String(), nil).
		WithContext(WithUserRole(context.Background(), "platform_admin"))
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestRequireOwnTenantOrPlatform_TenantOnOwnID(t *testing.T) {
	own := uuid.New()
	ctx := WithUserRole(context.Background(), "tenant_admin")
	ctx = WithTenantID(ctx, own)

	r := ownershipRouter()
	req := httptest.NewRequest(http.MethodGet, "/t/"+own.String(), nil).WithContext(ctx)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestRequireOwnTenantOrPlatform_TenantOnForeignID(t *testing.T) {
	own := uuid.New()
	ctx := WithUserRole(context.Background(), "tenant_admin")
	ctx = WithTenantID(ctx, own)

	foreign := uuid.New()
	r := ownershipRouter()
	req := httptest.NewRequest(http.MethodGet, "/t/"+foreign.String(), nil).WithContext(ctx)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rr.Code)
	}
}

func TestRequireOwnTenantOrPlatform_RejectsInvalidUUID(t *testing.T) {
	ctx := WithUserRole(context.Background(), "tenant_admin")
	ctx = WithTenantID(ctx, uuid.New())

	r := ownershipRouter()
	req := httptest.NewRequest(http.MethodGet, "/t/not-a-uuid", nil).WithContext(ctx)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}
}

func TestRequireOwnTenantOrPlatform_RejectsTenantRoleWithoutTenantID(t *testing.T) {
	r := ownershipRouter()
	req := httptest.NewRequest(http.MethodGet, "/t/"+uuid.New().String(), nil).
		WithContext(WithUserRole(context.Background(), "tenant_admin"))
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rr.Code)
	}
}

func TestRequireTenantScope_RejectsPlatformRole(t *testing.T) {
	h := RequireTenantScope(http.HandlerFunc(okHandler))
	req := httptest.NewRequest(http.MethodGet, "/", nil).
		WithContext(WithUserRole(context.Background(), "platform_admin"))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rr.Code)
	}
}

func TestRequireTenantScope_AllowsTenantRoleWithTenantID(t *testing.T) {
	ctx := WithUserRole(context.Background(), "tenant_admin")
	ctx = WithTenantID(ctx, uuid.New())
	h := RequireTenantScope(http.HandlerFunc(okHandler))
	req := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestRequirePermission_WithCache(t *testing.T) {
	cache := stubPermCache{perms: map[string][]string{
		"platform_admin": {"tenant.create", "tenant.read"},
		"tenant_admin":   {"tenant.read"},
	}}

	h := RequirePermission("tenant.create", cache)(http.HandlerFunc(okHandler))

	// platform_admin has tenant.create → 200.
	req := httptest.NewRequest(http.MethodPost, "/", nil).
		WithContext(WithUserRole(context.Background(), "platform_admin"))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 for platform_admin, got %d", rr.Code)
	}

	// tenant_admin lacks tenant.create → 403.
	req2 := httptest.NewRequest(http.MethodPost, "/", nil).
		WithContext(WithUserRole(context.Background(), "tenant_admin"))
	rr2 := httptest.NewRecorder()
	h.ServeHTTP(rr2, req2)
	if rr2.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for tenant_admin, got %d", rr2.Code)
	}
}
