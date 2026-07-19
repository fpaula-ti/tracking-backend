//go:build integration

package handler_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/identity/domain"
)

func tenantAdminToken(t *testing.T, env *testEnv) string {
	t.Helper()
	adminID := seedOfficeUser(t, env, "admin-users@test.com", "AdminPass123", "tenant_admin", false)
	tid := testTenantA
	return mintOfficeAccessToken(t, env, adminID, &tid, "tenant_admin")
}

func TestOfficeUsers_ListAndGet(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	operationsID := seedUserWithRole(t, env, &testTenantA, "finance-user@test.com", "operations")
	token := tenantAdminToken(t, env)

	listResp := getWithAuth(t, env.srv.URL+"/api/v1/users?page=1&page_size=10", token, tenantHeaders())
	defer listResp.Body.Close()
	require.Equal(t, http.StatusOK, listResp.StatusCode)

	var listResult map[string]any
	decodeBody(t, listResp, &listResult)
	items := listResult["data"].([]any)
	assert.GreaterOrEqual(t, len(items), 1)

	getResp := getWithAuth(t, fmt.Sprintf("%s/api/v1/users/%s", env.srv.URL, operationsID), token, tenantHeaders())
	defer getResp.Body.Close()
	require.Equal(t, http.StatusOK, getResp.StatusCode)

	var getWrap map[string]any
	decodeBody(t, getResp, &getWrap)
	user := getWrap["data"].(map[string]any)
	assert.Equal(t, operationsID.String(), user["id"])
}

func TestOfficeUsers_UpdateAndPatchStatus(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	operationsID := seedUserWithRole(t, env, &testTenantA, "finance-upd@test.com", "operations")
	token := tenantAdminToken(t, env)

	updateResp := putWithHeaders(t, fmt.Sprintf("%s/api/v1/users/%s", env.srv.URL, operationsID), map[string]any{
		"email":  "operations-updated@test.com",
		"phone":  "11988887777",
		"sector": "Ops",
	}, token, tenantHeaders())
	defer updateResp.Body.Close()
	require.Equal(t, http.StatusOK, updateResp.StatusCode)

	patchResp := patchWithAuth(t, fmt.Sprintf("%s/api/v1/users/%s/status", env.srv.URL, operationsID),
		map[string]any{"status": string(domain.UserStatusInactive)}, token, tenantHeaders())
	defer patchResp.Body.Close()
	require.Equal(t, http.StatusOK, patchResp.StatusCode)
}

func TestOfficeUsers_AssignAndRemoveRole(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	viewerID := seedUserWithRole(t, env, &testTenantA, "viewer-role@test.com", "viewer")
	token := tenantAdminToken(t, env)

	assignResp := postWithHeaders(t, fmt.Sprintf("%s/api/v1/users/%s/roles", env.srv.URL, viewerID),
		map[string]any{"role_name": "operations"}, token, tenantHeaders())
	defer assignResp.Body.Close()
	require.Equal(t, http.StatusCreated, assignResp.StatusCode)

	removeResp := deleteWithAuth(t, fmt.Sprintf("%s/api/v1/users/%s/roles/operations", env.srv.URL, viewerID), token, tenantHeaders())
	defer removeResp.Body.Close()
	require.Equal(t, http.StatusNoContent, removeResp.StatusCode)
}

func TestOfficeUsers_ListRolesCatalog(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	token := tenantAdminToken(t, env)
	resp := getWithAuth(t, env.srv.URL+"/api/v1/roles?scope=tenant", token, tenantHeaders())
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var wrap map[string]any
	decodeBody(t, resp, &wrap)
	items := wrap["data"].([]any)
	assert.NotEmpty(t, items)
}

func TestDriverChangePassword_HappyPath(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	tc, pc := seedDriver(t, env, "TCODE", "PCOD", "oldpass123", false)
	loginResp := post(t, env.srv.URL+"/auth/driver/login", map[string]string{
		"tenant_code": tc, "personal_code": pc, "password": "oldpass123",
	}, "")
	defer loginResp.Body.Close()
	require.Equal(t, http.StatusOK, loginResp.StatusCode)

	var loginWrap map[string]any
	decodeBody(t, loginResp, &loginWrap)
	token := loginWrap["data"].(map[string]any)["access_token"].(string)

	changeResp := post(t, env.srv.URL+"/auth/driver/change-password", map[string]string{
		"old_password": "oldpass123",
		"new_password": "newpass123",
	}, token)
	defer changeResp.Body.Close()
	require.Equal(t, http.StatusOK, changeResp.StatusCode)
}

func TestAdminDriverResetPassword_HappyPath(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	tc, pc := seedDriver(t, env, "RST01", "RSTP", "driverpass", false)
	ctx := context.Background()
	var driverUserID uuid.UUID
	require.NoError(t, env.pool.QueryRow(ctx, `
		SELECT user_id FROM driver_credentials WHERE tenant_code = $1 AND personal_code = $2
	`, tc, pc).Scan(&driverUserID))

	adminID := seedUserWithRole(t, env, &testTenantA, "route-mgr@test.com", "route_manager")
	tid := testTenantA
	token := mintOfficeAccessToken(t, env, adminID, &tid, "route_manager")

	resp := post(t, fmt.Sprintf("%s/admin/drivers/%s/reset-password", env.srv.URL, driverUserID), map[string]string{
		"new_password": "temp123456",
	}, token)
	defer resp.Body.Close()
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
}

func TestOfficeUsers_GetNotFound(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	token := tenantAdminToken(t, env)
	resp := getWithAuth(t, fmt.Sprintf("%s/api/v1/users/%s", env.srv.URL, uuid.New()), token, tenantHeaders())
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestOfficeUsers_AssignDuplicateRole_Conflict(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	operationsID := seedUserWithRole(t, env, &testTenantA, "dup-role@test.com", "operations")
	token := tenantAdminToken(t, env)

	resp := postWithHeaders(t, fmt.Sprintf("%s/api/v1/users/%s/roles", env.srv.URL, operationsID),
		map[string]any{"role_name": "operations"}, token, tenantHeaders())
	defer resp.Body.Close()
	assert.Equal(t, http.StatusConflict, resp.StatusCode)
}

func TestOfficeUsers_AssignInvalidRole_BadRequest(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	viewerID := seedUserWithRole(t, env, &testTenantA, "bad-role@test.com", "viewer")
	token := tenantAdminToken(t, env)

	resp := postWithHeaders(t, fmt.Sprintf("%s/api/v1/users/%s/roles", env.srv.URL, viewerID),
		map[string]any{"role_name": "driver"}, token, tenantHeaders())
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestOfficeUsers_RemoveLastTenantAdmin_Forbidden(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	isolatedTenant := uuid.New()
	ctx := context.Background()
	doc := strings.ReplaceAll(isolatedTenant.String(), "-", "")[:14]
	slug := fmt.Sprintf("iso-%s", isolatedTenant.String()[:8])
	_, err := env.pool.Exec(ctx, `
		INSERT INTO tenants (id, name, legal_name, document, email, phone, slug, destination_address, destination_lat, destination_lng, status, timezone, ibge_municipio_id)
		VALUES ($1, 'Isolated Tenant', 'Isolated LTDA', $2, $3, '+5511777777777', $4, 'Av. Paulista, 1000, São Paulo, SP', -23.5505200, -46.6333080, 'active', 'America/Sao_Paulo', 3550308)
	`, isolatedTenant, doc, "iso-"+isolatedTenant.String()[:8]+"@test.local", slug)
	require.NoError(t, err)

	adminID := seedUserWithRole(t, env, &isolatedTenant, "sole-admin-"+isolatedTenant.String()[:8]+"@test.com", "tenant_admin")
	tid := isolatedTenant
	token := mintOfficeAccessToken(t, env, adminID, &tid, "tenant_admin")
	headers := map[string]string{"X-Tenant-ID": isolatedTenant.String()}

	resp := deleteWithAuth(t, fmt.Sprintf("%s/api/v1/users/%s/roles/tenant_admin", env.srv.URL, adminID), token, headers)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	var body map[string]any
	decodeBody(t, resp, &body)
	errBody := body["error"].(map[string]any)
	assert.Equal(t, "LAST_TENANT_ADMIN", errBody["code"])
}

func TestOfficeUsers_RemoveUnknownRole_NotFound(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	viewerID := seedUserWithRole(t, env, &testTenantA, "no-role@test.com", "viewer")
	token := tenantAdminToken(t, env)

	resp := deleteWithAuth(t, fmt.Sprintf("%s/api/v1/users/%s/roles/operations", env.srv.URL, viewerID), token, tenantHeaders())
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestOfficeUsers_UpdateDuplicateEmail_Conflict(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	seedUserWithRole(t, env, &testTenantA, "existing@test.com", "operations")
	targetID := seedUserWithRole(t, env, &testTenantA, "target@test.com", "viewer")
	token := tenantAdminToken(t, env)

	resp := putWithHeaders(t, fmt.Sprintf("%s/api/v1/users/%s", env.srv.URL, targetID), map[string]any{
		"email": "existing@test.com",
	}, token, tenantHeaders())
	defer resp.Body.Close()
	assert.Equal(t, http.StatusConflict, resp.StatusCode)
}

func TestOfficeUsers_UpdateEmptyBody_BadRequest(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	viewerID := seedUserWithRole(t, env, &testTenantA, "empty-upd@test.com", "viewer")
	token := tenantAdminToken(t, env)

	resp := putWithHeaders(t, fmt.Sprintf("%s/api/v1/users/%s", env.srv.URL, viewerID), map[string]any{}, token, tenantHeaders())
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestDriverChangePassword_WrongOldPassword(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	tc, pc := seedDriver(t, env, "TCODE2", "PCO2", "correctpass", false)
	loginResp := post(t, env.srv.URL+"/auth/driver/login", map[string]string{
		"tenant_code": tc, "personal_code": pc, "password": "correctpass",
	}, "")
	defer loginResp.Body.Close()
	require.Equal(t, http.StatusOK, loginResp.StatusCode)

	var loginWrap map[string]any
	decodeBody(t, loginResp, &loginWrap)
	token := loginWrap["data"].(map[string]any)["access_token"].(string)

	changeResp := post(t, env.srv.URL+"/auth/driver/change-password", map[string]string{
		"old_password": "wrongpass",
		"new_password": "newpass123",
	}, token)
	defer changeResp.Body.Close()
	assert.Equal(t, http.StatusUnprocessableEntity, changeResp.StatusCode)
}

func TestAdminDriverResetPassword_WeakPassword(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	tc, pc := seedDriver(t, env, "RST02", "RST2", "driverpass", false)
	ctx := context.Background()
	var driverUserID uuid.UUID
	require.NoError(t, env.pool.QueryRow(ctx, `
		SELECT user_id FROM driver_credentials WHERE tenant_code = $1 AND personal_code = $2
	`, tc, pc).Scan(&driverUserID))

	adminID := seedUserWithRole(t, env, &testTenantA, "route-mgr2@test.com", "route_manager")
	tid := testTenantA
	token := mintOfficeAccessToken(t, env, adminID, &tid, "route_manager")

	resp := post(t, fmt.Sprintf("%s/admin/drivers/%s/reset-password", env.srv.URL, driverUserID), map[string]string{
		"new_password": "short",
	}, token)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestPassengerActivation_InvalidCode(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	resp := post(t, env.srv.URL+"/auth/passenger/activate", map[string]string{
		"activation_code": "ZZZZZZ",
	}, "")
	defer resp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestOfficeUsers_GetInvalidUserID(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	token := tenantAdminToken(t, env)
	resp := getWithAuth(t, fmt.Sprintf("%s/api/v1/users/not-a-uuid", env.srv.URL), token, tenantHeaders())
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestOfficeUsers_ListRolesInvalidScope(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	token := tenantAdminToken(t, env)
	resp := getWithAuth(t, env.srv.URL+"/api/v1/roles?scope=invalid", token, tenantHeaders())
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestOfficeUsers_GetCrossTenantUser_NotFound(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	ctx := context.Background()
	_, err := env.pool.Exec(ctx, `
		INSERT INTO tenants (id, name, legal_name, document, email, phone, slug, destination_address, destination_lat, destination_lng, status, timezone, ibge_municipio_id)
		VALUES ($1, 'Tenant B', 'Tenant B LTDA', '22333444000155', 'b@test.com', '+5511888888888', 'tenant-b-office', 'Av. Paulista, 1000, São Paulo, SP', -23.5505200, -46.6333080, 'active', 'America/Sao_Paulo', 3550308)
		ON CONFLICT (id) DO NOTHING
	`, testTenantB)
	require.NoError(t, err)

	otherTenantUser := seedUserWithRole(t, env, &testTenantB, "other-tenant@test.com", "operations")
	token := tenantAdminToken(t, env)

	resp := getWithAuth(t, fmt.Sprintf("%s/api/v1/users/%s", env.srv.URL, otherTenantUser), token, tenantHeaders())
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestOfficeUsers_AssignRoleEmptyName_BadRequest(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	viewerID := seedUserWithRole(t, env, &testTenantA, "empty-role@test.com", "viewer")
	token := tenantAdminToken(t, env)

	resp := postWithHeaders(t, fmt.Sprintf("%s/api/v1/users/%s/roles", env.srv.URL, viewerID),
		map[string]any{"role_name": "  "}, token, tenantHeaders())
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}
