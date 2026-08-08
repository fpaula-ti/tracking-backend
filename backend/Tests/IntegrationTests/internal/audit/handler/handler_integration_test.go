//go:build integration

package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	auditapp "github.com/FlavioVilaca/tracking/internal/audit/application"
	audithandler "github.com/FlavioVilaca/tracking/internal/audit/handler"
	auditinfra "github.com/FlavioVilaca/tracking/internal/audit/infrastructure"
	identityinfra "github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

func auditFreshCNPJ() string {
	return testfixtures.FreshTenantCNPJ()
}

func assignRoleAudit(t *testing.T, pool *pgxpool.Pool, userID, tenantID uuid.UUID, roleName string) {
	t.Helper()
	ctx := context.Background()
	var urTenant any = tenantID
	if strings.HasPrefix(roleName, "platform_") {
		urTenant = nil
	}
	_, err := pool.Exec(ctx, `
		INSERT INTO user_roles (user_id, role_id, tenant_id)
		SELECT $1, r.id, $2 FROM roles r WHERE r.name = $3
		ON CONFLICT (user_id, role_id, tenant_id) DO NOTHING
	`, userID, urTenant, roleName)
	require.NoError(t, err)
}

func insertAuditLog(t *testing.T, pool *pgxpool.Pool, tenantID, actorID uuid.UUID, action, entityType string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var id uuid.UUID
	err := pool.QueryRow(ctx, `
		INSERT INTO audit_logs (tenant_id, actor_user_id, actor_role, action, entity_type, diff_json)
		VALUES ($1, $2, 'tenant_admin', $3, $4, '{}'::jsonb)
		RETURNING id
	`, tenantID, actorID, action, entityType).Scan(&id)
	require.NoError(t, err)
	return id
}

func auditRouter(t *testing.T, pool *pgxpool.Pool, tenantID *uuid.UUID, userID uuid.UUID, role string) *httptest.Server {
	t.Helper()
	ctx := context.Background()
	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	require.NoError(t, permCache.Load(ctx))

	repo := auditinfra.NewRepository(pool)
	svc := auditapp.NewService(repo, 64)
	t.Cleanup(func() { svc.Close() })

	h := audithandler.New(
		auditapp.NewListAuditLogsUseCase(repo),
		auditapp.NewGetAuditLogUseCase(repo),
		auditapp.NewRequestAuditExportUseCase(svc),
	)

	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			c := middleware.WithUserID(req.Context(), userID)
			c = middleware.WithUserRole(c, role)
			if tenantID != nil {
				c = middleware.WithTenantID(c, *tenantID)
			}
			next.ServeHTTP(w, req.WithContext(c))
		})
	})
	r.With(middleware.RequirePermission("audit.read", permCache)).Get("/api/v1/audit-logs", h.List)
	r.With(middleware.RequirePermission("audit.read", permCache)).Get("/api/v1/audit-logs/{auditLogId}", h.Get)
	r.With(middleware.RequirePermission("audit.export", permCache)).Post("/api/v1/audit-log-exports", h.Export)

	return httptest.NewServer(r)
}

func TestAudit_TenantAdmin_ListScopedToTenant(t *testing.T) {
	pool := requireSharedPool(t)

	tenantA := testfixtures.SeedTenant(t, pool, "AuditA", auditFreshCNPJ())
	userA := testfixtures.SeedUser(t, pool, tenantA)
	assignRoleAudit(t, pool, userA, tenantA, "tenant_admin")

	tenantB := testfixtures.SeedTenant(t, pool, "AuditB", auditFreshCNPJ())
	userB := testfixtures.SeedUser(t, pool, tenantB)
	assignRoleAudit(t, pool, userB, tenantB, "tenant_admin")

	insertAuditLog(t, pool, tenantA, userA, "create", "route")
	insertAuditLog(t, pool, tenantB, userB, "create", "route")

	srv := auditRouter(t, pool, &tenantA, userA, "tenant_admin")
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/audit-logs?page=1&per_page=10")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var env map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
	data := env["data"].([]any)
	require.Len(t, data, 1)
}

func TestAudit_TenantAdmin_GetOtherTenantReturns404(t *testing.T) {
	pool := requireSharedPool(t)

	tenantA := testfixtures.SeedTenant(t, pool, "AuditA2", auditFreshCNPJ())
	userA := testfixtures.SeedUser(t, pool, tenantA)
	assignRoleAudit(t, pool, userA, tenantA, "tenant_admin")

	tenantB := testfixtures.SeedTenant(t, pool, "AuditB2", auditFreshCNPJ())
	userB := testfixtures.SeedUser(t, pool, tenantB)
	assignRoleAudit(t, pool, userB, tenantB, "tenant_admin")

	logB := insertAuditLog(t, pool, tenantB, userB, "update", "route")

	srv := auditRouter(t, pool, &tenantA, userA, "tenant_admin")
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/audit-logs/" + logB.String())
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestAudit_TenantAdmin_GetOwnLog200(t *testing.T) {
	pool := requireSharedPool(t)

	tenantA := testfixtures.SeedTenant(t, pool, "AuditA4", auditFreshCNPJ())
	userA := testfixtures.SeedUser(t, pool, tenantA)
	assignRoleAudit(t, pool, userA, tenantA, "tenant_admin")

	logID := insertAuditLog(t, pool, tenantA, userA, "create", "route")

	srv := auditRouter(t, pool, &tenantA, userA, "tenant_admin")
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/audit-logs/" + logID.String())
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var env map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
	data := env["data"].(map[string]any)
	attrs := data["attributes"].(map[string]any)
	require.Equal(t, logID.String(), attrs["id"])
}

func TestAudit_TenantAdmin_ExportAcceptedAndWritesExportAuditRow(t *testing.T) {
	pool := requireSharedPool(t)

	tenantA := testfixtures.SeedTenant(t, pool, "AuditA3", auditFreshCNPJ())
	userA := testfixtures.SeedUser(t, pool, tenantA)
	assignRoleAudit(t, pool, userA, tenantA, "tenant_admin")

	srv := auditRouter(t, pool, &tenantA, userA, "tenant_admin")
	defer srv.Close()

	ctx := context.Background()
	var before int64
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action = 'export' AND entity_type = 'audit_logs'`).Scan(&before))

	body := map[string]any{
		"data": map[string]any{
			"type": "audit_log_export",
			"attributes": map[string]any{
				"format": "csv",
			},
		},
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/audit-log-exports", bytes.NewReader(b))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	bodyStr := readBodyString(resp.Body)
	require.Equal(t, http.StatusAccepted, resp.StatusCode, bodyStr)

	var after int64
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action = 'export' AND entity_type = 'audit_logs'`).Scan(&after))
	require.Equal(t, before+1, after)
}

func readBodyString(rc io.ReadCloser) string {
	b, _ := io.ReadAll(rc)
	return string(b)
}

func TestAudit_PlatformOperations_ExportForbidden(t *testing.T) {
	pool := requireSharedPool(t)

	uid := uuid.New()
	ctx := context.Background()
	_, err := pool.Exec(ctx, `
		INSERT INTO users (id, tenant_id, name, email, status)
		VALUES ($1, NULL, 'PlatOp', $2, 'active')
	`, uid, fmt.Sprintf("platop-%s@test.com", uid.String()[:8]))
	require.NoError(t, err)
	assignRoleAudit(t, pool, uid, uuid.Nil, "platform_operations")

	srv := auditRouter(t, pool, nil, uid, "platform_operations")
	defer srv.Close()

	body := map[string]any{
		"data": map[string]any{
			"type":       "audit_log_export",
			"attributes": map[string]any{"format": "csv"},
		},
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/audit-log-exports", bytes.NewReader(b))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
}
