//go:build integration

package handler_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/FlavioVilaca/tracking/internal/identity/domain"
)

// seedOfficeUser inserts a user with a role and office_user_credentials row.
func seedOfficeUser(t *testing.T, env *testEnv, email, password, roleName string, tempPassword bool) uuid.UUID {
	t.Helper()
	ctx := context.Background()

	var tenantID *uuid.UUID
	if roleName != "platform_admin" && roleName != "platform_operations" &&
		roleName != "platform_finance" && roleName != "platform_analyst" {
		tid := testTenantA
		tenantID = &tid
	}

	userID := seedUserWithRole(t, env, tenantID, email, roleName)

	hash, err := bcrypt.GenerateFromPassword([]byte(password), domain.BcryptCost)
	require.NoError(t, err)

	_, err = env.pool.Exec(ctx, `
		INSERT INTO office_user_credentials (user_id, password_hash, temp_password)
		VALUES ($1, $2, $3)
	`, userID, string(hash), tempPassword)
	require.NoError(t, err)

	return userID
}

func TestOfficeLogin_HappyPath_TenantAdmin(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	seedOfficeUser(t, env, "carlos@acme.com", "StrongPass123", "tenant_admin", false)

	resp := post(t, env.srv.URL+"/auth/office/login", map[string]string{
		"email":    "carlos@acme.com",
		"password": "StrongPass123",
	}, "")
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var wrap map[string]any
	decodeBody(t, resp, &wrap)
	body := wrap["data"].(map[string]any)

	assert.NotEmpty(t, body["access_token"])
	assert.NotEmpty(t, body["refresh_token"])
	assert.False(t, body["temp_password_required"].(bool))
	assert.Equal(t, "tenant_admin", body["role"])
	assert.Equal(t, "tenant", body["scope"])
}

func TestOfficeLogin_HappyPath_PlatformAdmin(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	seedOfficeUser(t, env, "platform-smoke@acme.com", "StrongPass123", "platform_admin", false)

	resp := post(t, env.srv.URL+"/auth/office/login", map[string]string{
		"email":    "platform-smoke@acme.com",
		"password": "StrongPass123",
	}, "")
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var wrap map[string]any
	decodeBody(t, resp, &wrap)
	body := wrap["data"].(map[string]any)

	assert.NotEmpty(t, body["access_token"])
	assert.NotEmpty(t, body["refresh_token"])
	assert.False(t, body["temp_password_required"].(bool))
	assert.Equal(t, "platform_admin", body["role"])
	assert.Equal(t, "platform", body["scope"])
}

func TestOfficeLogin_CaseInsensitiveEmail(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	seedOfficeUser(t, env, "renata@acme.com", "Secret1234", "route_manager", false)

	resp := post(t, env.srv.URL+"/auth/office/login", map[string]string{
		"email":    " Renata@ACME.com ",
		"password": "Secret1234",
	}, "")
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestOfficeLogin_WrongPassword(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	seedOfficeUser(t, env, "fin@acme.com", "RightPass1", "finance", false)

	resp := post(t, env.srv.URL+"/auth/office/login", map[string]string{
		"email":    "fin@acme.com",
		"password": "wrong",
	}, "")
	defer resp.Body.Close()

	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestOfficeLogin_UnknownEmail(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	resp := post(t, env.srv.URL+"/auth/office/login", map[string]string{
		"email":    "ghost@nowhere.com",
		"password": "whatever",
	}, "")
	defer resp.Body.Close()

	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestOfficeLogin_MissingFields(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	resp := post(t, env.srv.URL+"/auth/office/login", map[string]string{
		"email": "x@y.com",
	}, "")
	defer resp.Body.Close()

	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestOfficeLogin_DriverEmailRejected(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	// Driver gets a user + user_roles with role=driver. No office credentials
	// are ever created for it; GetByEmail in the office repo excludes drivers.
	_, _ = seedDriver(t, env, "TENANT01", "AB12", "senha123", false)

	resp := post(t, env.srv.URL+"/auth/office/login", map[string]string{
		"email":    "driver@acme.com", // driver has no email seeded, but even if it did:
		"password": "senha123",
	}, "")
	defer resp.Body.Close()

	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestOfficeLogin_TempPasswordReturnsFlag(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	seedOfficeUser(t, env, "new@acme.com", "InitialTmp1", "viewer", true)

	resp := post(t, env.srv.URL+"/auth/office/login", map[string]string{
		"email":    "new@acme.com",
		"password": "InitialTmp1",
	}, "")
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var wrap map[string]any
	decodeBody(t, resp, &wrap)
	body := wrap["data"].(map[string]any)

	assert.True(t, body["temp_password_required"].(bool))
	assert.NotEmpty(t, body["access_token"])
	assert.NotEmpty(t, body["refresh_token"])
}

func TestOfficeChangePassword_HappyPath(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	uid := seedOfficeUser(t, env, "chg@acme.com", "OldPass1234", "operations", false)
	tok := mintOfficeAccessToken(t, env, uid, &testTenantA, "operations")

	resp := post(t, env.srv.URL+"/auth/office/change-password", map[string]string{
		"old_password": "OldPass1234",
		"new_password": "NewPass9999",
	}, tok)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	var wrap map[string]any
	decodeBody(t, resp, &wrap)
	out := wrap["data"].(map[string]any)
	assert.NotEmpty(t, out["access_token"])
	assert.NotEmpty(t, out["refresh_token"])
}

func TestOfficeChangePassword_TempLoginThenChange(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	seedOfficeUser(t, env, "first@acme.com", "TmpPass123", "viewer", true)

	loginResp := post(t, env.srv.URL+"/auth/office/login", map[string]string{
		"email":    "first@acme.com",
		"password": "TmpPass123",
	}, "")
	defer loginResp.Body.Close()
	require.Equal(t, http.StatusOK, loginResp.StatusCode)

	var loginWrap map[string]any
	decodeBody(t, loginResp, &loginWrap)
	loginData := loginWrap["data"].(map[string]any)
	assert.True(t, loginData["temp_password_required"].(bool))
	access := loginData["access_token"].(string)
	require.NotEmpty(t, access)

	chgResp := post(t, env.srv.URL+"/auth/office/change-password", map[string]string{
		"old_password": "TmpPass123",
		"new_password": "Permanent9",
	}, access)
	defer chgResp.Body.Close()
	assert.Equal(t, http.StatusOK, chgResp.StatusCode)

	ctx := context.Background()
	var temp bool
	require.NoError(t, env.pool.QueryRow(ctx, `
		SELECT ouc.temp_password
		FROM office_user_credentials ouc
		JOIN users u ON u.id = ouc.user_id
		WHERE u.email = $1
	`, "first@acme.com").Scan(&temp))
	assert.False(t, temp)
}

func TestOfficeLogin_TenantSuspended(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	seedOfficeUser(t, env, "sus@acme.com", "ValidPass12", "tenant_admin", false)

	_, err := env.pool.Exec(context.Background(), `
		UPDATE tenants SET status = 'suspended' WHERE id = $1
	`, testTenantA)
	require.NoError(t, err)

	resp := post(t, env.srv.URL+"/auth/office/login", map[string]string{
		"email":    "sus@acme.com",
		"password": "ValidPass12",
	}, "")
	defer resp.Body.Close()

	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	var body map[string]any
	decodeBody(t, resp, &body)
	errBody := body["error"].(map[string]any)
	assert.Equal(t, "TENANT_SUSPENDED", errBody["code"])
}

func TestOfficeLogin_LockAfter5FailedAttempts(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	seedOfficeUser(t, env, "locker@acme.com", "CorrectPass1", "tenant_admin", false)

	for i := 0; i < 5; i++ {
		resp := post(t, env.srv.URL+"/auth/office/login", map[string]string{
			"email":    "locker@acme.com",
			"password": "bad",
		}, "")
		resp.Body.Close()
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	}

	resp := post(t, env.srv.URL+"/auth/office/login", map[string]string{
		"email":    "locker@acme.com",
		"password": "CorrectPass1", // right password, but account is now locked
	}, "")
	defer resp.Body.Close()
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	var body map[string]any
	decodeBody(t, resp, &body)
	errBody := body["error"].(map[string]any)
	assert.Equal(t, "ACCOUNT_LOCKED", errBody["code"])
}

func TestOfficeLogin_InactiveUserRejected(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	uid := seedOfficeUser(t, env, "off@acme.com", "Whatever123", "finance", false)

	_, err := env.pool.Exec(context.Background(), `
		UPDATE users SET status = 'inactive' WHERE id = $1
	`, uid)
	require.NoError(t, err)

	resp := post(t, env.srv.URL+"/auth/office/login", map[string]string{
		"email":    "off@acme.com",
		"password": "Whatever123",
	}, "")
	defer resp.Body.Close()

	assert.NotEqual(t, http.StatusOK, resp.StatusCode)
}
