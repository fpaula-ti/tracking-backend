package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

func TestPlatformActiveTenantFromHeader_SetsTenantForPlatformRole(t *testing.T) {
	tid := uuid.MustParse("11111111-1111-1111-1111-111111111111")

	var got uuid.UUID
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = platformmw.TenantIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})

	wrapped := platformmw.PlatformActiveTenantFromHeader(inner)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Active-Tenant-ID", tid.String())
	ctx := platformmw.WithUserRole(req.Context(), "platform_admin")
	rec := httptest.NewRecorder()
	wrapped.ServeHTTP(rec, req.WithContext(ctx))

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, tid, got)
}

func TestPlatformActiveTenantFromHeader_RequiresHeaderWhenNoJWTTenant(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("next must not run — would panic on TenantIDFromContext in handlers")
	})
	wrapped := platformmw.PlatformActiveTenantFromHeader(inner)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	ctx := platformmw.WithUserRole(req.Context(), "platform_admin")
	rec := httptest.NewRecorder()
	wrapped.ServeHTTP(rec, req.WithContext(ctx))
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestPlatformActiveTenantFromHeader_InvalidUUID(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("next must not run")
	})
	wrapped := platformmw.PlatformActiveTenantFromHeader(inner)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Active-Tenant-ID", "not-a-uuid")
	ctx := platformmw.WithUserRole(req.Context(), "platform_admin")
	rec := httptest.NewRecorder()
	wrapped.ServeHTTP(rec, req.WithContext(ctx))
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestPlatformActiveTenantFromHeader_IgnoredWhenJWTTenantPresent(t *testing.T) {
	jwtTid := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	headerTid := uuid.MustParse("33333333-3333-3333-3333-333333333333")

	var got uuid.UUID
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = platformmw.TenantIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})
	wrapped := platformmw.PlatformActiveTenantFromHeader(inner)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Active-Tenant-ID", headerTid.String())
	ctx := platformmw.WithTenantID(req.Context(), jwtTid)
	ctx = platformmw.WithUserRole(ctx, "platform_admin")
	rec := httptest.NewRecorder()
	wrapped.ServeHTTP(rec, req.WithContext(ctx))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, jwtTid, got)
}
