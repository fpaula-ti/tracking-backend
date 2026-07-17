//go:build integration

package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"golang.org/x/crypto/bcrypt"

	"github.com/FlavioVilaca/tracking/internal/identity/application"
	"github.com/FlavioVilaca/tracking/internal/identity/domain"
	identityhandler "github.com/FlavioVilaca/tracking/internal/identity/handler"
	"github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
	platformintegrationtest "github.com/FlavioVilaca/tracking/internal/platform/integrationtest"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
	"github.com/FlavioVilaca/tracking/internal/platform/database"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

const (
	jwtSigningKey = "test-signing-key-for-integration-tests-only"
	accessTTL     = time.Hour
)

var (
	testTenantA = uuid.MustParse("00000000-0000-0000-0000-000000000001")
	testTenantB = uuid.MustParse("00000000-0000-0000-0000-000000000002")

	sharedPool      *pgxpool.Pool
	sharedContainer testcontainers.Container
)

func TestMain(m *testing.M) {
	ctx := context.Background()

	pool, container, err := platformintegrationtest.StartPostgresContainer(ctx)
	if err != nil {
		log.Printf("skipping identity handler integration tests: %v", err)
		os.Exit(0)
	}
	sharedPool = pool
	sharedContainer = container

	if err := platformintegrationtest.ApplyMigrations(ctx, pool, testfixtures.MigrationPathsRelative()); err != nil {
		log.Fatalf("migrations: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO tenants (
			id, name, legal_name, document, email, phone, slug,
			address_street, address_number, address_city, address_state, address_zip,
			lat, lng, status, timezone, ibge_municipio_id
		) VALUES (
			'00000000-0000-0000-0000-000000000001', 'Test Tenant', 'Test Tenant LTDA',
			'11222333000181', 'tenant@test.com', '+5511999999999', 'test-tenant-a',
			'Rua Test', '100', 'São Paulo', 'SP', '01310100',
			-23.5505200, -46.6333080, 'active', 'America/Sao_Paulo', 3550308
		)
		ON CONFLICT (id) DO NOTHING
	`)
	if err != nil {
		log.Fatalf("seed tenant A: %v", err)
	}

	code := m.Run()

	pool.Close()
	_ = container.Terminate(ctx)
	os.Exit(code)
}

type testEnv struct {
	srv            *httptest.Server
	pool           *pgxpool.Pool
	jwtIssuer      *infrastructure.HMACJWTIssuer
	credRepo       *infrastructure.DriverCredentialsRepositoryPostgres
	officeCredRepo *infrastructure.OfficeUserCredentialsRepositoryPostgres
	activRepo      *infrastructure.PassengerActivationRepositoryPostgres
	refreshRepo    *infrastructure.RefreshTokenRepositoryPostgres
	userRepo       *infrastructure.UserRepositoryPostgres
	cleanup        func()
}

func setupTestEnv(t *testing.T) *testEnv {
	t.Helper()
	if sharedPool == nil {
		t.Skip("postgres container not available (TestMain skipped)")
	}

	ctx := context.Background()
	pool := sharedPool

	// Ensure tenant A is active (some tests suspend it temporarily).
	_, err := pool.Exec(ctx, `
		UPDATE tenants SET status = 'active' WHERE id = '00000000-0000-0000-0000-000000000001'
	`)
	require.NoError(t, err)

	jwtIssuer := infrastructure.NewHMACJWTIssuer(infrastructure.HMACSigningKeys{
		Current:  jwtSigningKey,
		Previous: "",
	}, accessTTL)
	tenantAdapter := infrastructure.NewTenantStatusAdapter(pool)
	credRepo := infrastructure.NewDriverCredentialsRepository(pool)
	officeCredRepo := infrastructure.NewOfficeUserCredentialsRepository(pool)
	activRepo := infrastructure.NewPassengerActivationRepository(pool)
	refreshRepo := infrastructure.NewRefreshTokenRepository(pool)
	userRepo := infrastructure.NewUserRepository(pool)
	permRepo := infrastructure.NewPermissionRepository(pool)
	deviceRepo := infrastructure.NewDeviceTokenRepository(pool)

	txManager := database.NewPgxTxManager(pool)

	driverLoginUC := application.NewDriverLoginUseCase(credRepo, refreshRepo, userRepo, permRepo, tenantAdapter, jwtIssuer, txManager)
	changePassUC := application.NewDriverChangePasswordUseCase(credRepo, refreshRepo, jwtIssuer)
	resetPassUC := application.NewAdminDriverResetPasswordUseCase(credRepo, refreshRepo)
	activateUC := application.NewPassengerActivateUseCase(activRepo, refreshRepo, userRepo, permRepo, jwtIssuer, txManager)
	refreshUC := application.NewRefreshTokenUseCase(refreshRepo, userRepo, permRepo, jwtIssuer, txManager)
	logoutUC := application.NewLogoutUseCase(refreshRepo)
	upsertDriverTokenUC := application.NewUpsertDriverDeviceTokenUseCase(deviceRepo)
	upsertPassengerTokenUC := application.NewUpsertPassengerDeviceTokenUseCase(deviceRepo)
	createUserUC := application.NewCreateUserUseCase(userRepo, officeCredRepo, txManager)
	officeLoginUC := application.NewOfficeLoginUseCase(officeCredRepo, refreshRepo, userRepo, permRepo, tenantAdapter, jwtIssuer, txManager)
	officeChangePasswordUC := application.NewOfficeChangePasswordUseCase(officeCredRepo, refreshRepo, jwtIssuer)
	listOfficeUsersUC := application.NewListOfficeUsersUseCase(userRepo)
	getOfficeUserUC := application.NewGetOfficeUserUseCase(userRepo)
	listOfficeRoleCatalogUC := application.NewListTenantRolesUseCase(userRepo)
	updateOfficeUserUC := application.NewUpdateOfficeUserUseCase(userRepo)
	patchOfficeUserStatusUC := application.NewPatchOfficeUserStatusUseCase(userRepo)
	assignOfficeUserRoleUC := application.NewAssignOfficeUserRoleUseCase(userRepo, nil)
	removeOfficeUserRoleUC := application.NewRemoveOfficeUserRoleUseCase(userRepo, nil)
	officeUsersH := identityhandler.NewOfficeUsersHandler(
		listOfficeUsersUC, getOfficeUserUC, listOfficeRoleCatalogUC,
		updateOfficeUserUC, patchOfficeUserStatusUC, assignOfficeUserRoleUC, removeOfficeUserRoleUC,
	)

	h := identityhandler.New(
		driverLoginUC, changePassUC, resetPassUC, activateUC,
		refreshUC, logoutUC, upsertDriverTokenUC, upsertPassengerTokenUC,
		createUserUC, officeLoginUC, officeChangePasswordUC,
		nil,
	)

	jwtAdapter := infrastructure.NewJWTMiddlewareAdapter(jwtIssuer)
	permCache := infrastructure.NewInMemoryPermissionCache(pool)
	require.NoError(t, permCache.Load(ctx))

	jwtMW := middleware.DualIssuerJWT(jwtAdapter, nil)

	r := chi.NewRouter()

	// Public auth routes (no JWT required)
	r.Post("/auth/driver/login", h.HandleDriverLogin())
	r.Post("/auth/office/login", h.HandleOfficeLogin())
	r.Post("/auth/passenger/activate", h.HandlePassengerActivate())
	r.Post("/auth/token/refresh", h.HandleRefreshToken())

	// Protected routes (JWT required)
	r.Group(func(r chi.Router) {
		r.Use(jwtMW)
		r.Post("/auth/driver/change-password", h.HandleDriverChangePassword())
		r.Post("/auth/office/change-password", h.HandleOfficeChangePassword())
		r.Post("/auth/logout", h.HandleLogout())
		r.Put("/drivers/me/device-tokens", h.HandleUpsertDriverDeviceToken())
		r.Put("/passengers/me/device-tokens", h.HandleUpsertPassengerDeviceToken())
		usersAPI := chi.NewRouter()
		usersAPI.Use(middleware.PlatformActiveTenantFromHeader)
		usersAPI.With(middleware.RequirePermission("user.read", permCache)).Get("/", officeUsersH.HandleList())
		usersAPI.With(middleware.RequirePermission("user.create", permCache)).Post("/", h.HandleCreateUser())
		usersAPI.With(middleware.RequirePermission("user.read", permCache)).Get("/{userId}", officeUsersH.HandleGet())
		usersAPI.With(middleware.RequirePermission("user.update", permCache)).Put("/{userId}", officeUsersH.HandleUpdate())
		usersAPI.With(middleware.RequirePermission("user.update", permCache)).Patch("/{userId}/status", officeUsersH.HandlePatchStatus())
		usersAPI.With(middleware.RequirePermission("user.update", permCache)).Post("/{userId}/roles", officeUsersH.HandleAssignRole())
		usersAPI.With(middleware.RequirePermission("user.update", permCache)).Delete("/{userId}/roles/{roleName}", officeUsersH.HandleRemoveRole())
		r.Mount("/api/v1/users", usersAPI)
		r.With(middleware.PlatformActiveTenantFromHeader, middleware.RequirePermission("user.read", permCache)).
			Get("/api/v1/roles", officeUsersH.HandleListRoles())
	})

	// Admin routes (JWT + driver.manage permission)
	r.Group(func(r chi.Router) {
		r.Use(jwtMW)
		r.Post("/admin/drivers/{id}/reset-password", h.HandleAdminDriverResetPassword())
	})

	srv := httptest.NewServer(r)

	return &testEnv{
		srv:            srv,
		pool:           pool,
		jwtIssuer:      jwtIssuer,
		credRepo:       credRepo,
		officeCredRepo: officeCredRepo,
		activRepo:      activRepo,
		refreshRepo:    refreshRepo,
		userRepo:       userRepo,
		cleanup: func() {
			srv.Close()
		},
	}
}

// ─────────────────────────────────────────────
// Helpers
// ─────────────────────────────────────────────

func post(t *testing.T, url string, body any, authToken string) *http.Response {
	t.Helper()
	b, err := json.Marshal(body)
	require.NoError(t, err)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	if authToken != "" {
		req.Header.Set("Authorization", "Bearer "+authToken)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func postWithHeaders(t *testing.T, url string, body any, authToken string, headers map[string]string) *http.Response {
	t.Helper()
	b, err := json.Marshal(body)
	require.NoError(t, err)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	if authToken != "" {
		req.Header.Set("Authorization", "Bearer "+authToken)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func putWithHeaders(t *testing.T, url string, body any, authToken string, headers map[string]string) *http.Response {
	t.Helper()
	b, err := json.Marshal(body)
	require.NoError(t, err)
	req, err := http.NewRequest(http.MethodPut, url, bytes.NewReader(b))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	if authToken != "" {
		req.Header.Set("Authorization", "Bearer "+authToken)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func put(t *testing.T, url string, body any, authToken string) *http.Response {
	t.Helper()
	b, err := json.Marshal(body)
	require.NoError(t, err)
	req, err := http.NewRequest(http.MethodPut, url, bytes.NewReader(b))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	if authToken != "" {
		req.Header.Set("Authorization", "Bearer "+authToken)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func getWithAuth(t *testing.T, url string, authToken string, headers map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	require.NoError(t, err)
	if authToken != "" {
		req.Header.Set("Authorization", "Bearer "+authToken)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func patchWithAuth(t *testing.T, url string, body any, authToken string, headers map[string]string) *http.Response {
	t.Helper()
	b, err := json.Marshal(body)
	require.NoError(t, err)
	req, err := http.NewRequest(http.MethodPatch, url, bytes.NewReader(b))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	if authToken != "" {
		req.Header.Set("Authorization", "Bearer "+authToken)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func deleteWithAuth(t *testing.T, url string, authToken string, headers map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodDelete, url, nil)
	require.NoError(t, err)
	if authToken != "" {
		req.Header.Set("Authorization", "Bearer "+authToken)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func tenantHeaders() map[string]string {
	return map[string]string{"X-Tenant-ID": testTenantA.String()}
}

func decodeBody(t *testing.T, resp *http.Response, out any) {
	t.Helper()
	defer resp.Body.Close()
	require.NoError(t, json.NewDecoder(resp.Body).Decode(out))
}

func seedUserWithRole(t *testing.T, env *testEnv, userTenantID *uuid.UUID, email string, roleName string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var uid uuid.UUID
	var tid any
	if userTenantID != nil {
		tid = *userTenantID
	} else {
		tid = nil
	}
	require.NoError(t, env.pool.QueryRow(ctx, `
		INSERT INTO users (tenant_id, name, email, status)
		VALUES ($1, 'Office User', $2, 'active')
		RETURNING id
	`, tid, email).Scan(&uid))

	var roleID uuid.UUID
	require.NoError(t, env.pool.QueryRow(ctx, `SELECT id FROM roles WHERE name = $1`, roleName).Scan(&roleID))

	var urTenant any = tid
	if strings.HasPrefix(roleName, "platform_") {
		urTenant = nil
	}
	_, err := env.pool.Exec(ctx, `
		INSERT INTO user_roles (user_id, role_id, tenant_id)
		VALUES ($1, $2, $3)
	`, uid, roleID, urTenant)
	require.NoError(t, err)
	return uid
}

func mintOfficeAccessToken(t *testing.T, env *testEnv, userID uuid.UUID, tokenTenantID *uuid.UUID, role string) string {
	t.Helper()
	scope := "tenant"
	if strings.HasPrefix(role, "platform_") {
		scope = "platform"
	}
	raw, err := env.jwtIssuer.IssueAccessToken(domain.JWTClaims{
		UserID:   userID,
		TenantID: tokenTenantID,
		Role:     role,
		Scope:    scope,
	})
	require.NoError(t, err)
	return raw
}

// seedDriver inserts a user + driver_credentials and returns the raw password and lookup codes.
func seedDriver(t *testing.T, env *testEnv, tenantCode, personalCode, password string, tempPw bool) (string, string) {
	t.Helper()
	ctx := context.Background()

	uniq := fmt.Sprintf("%04x", crc32.ChecksumIEEE([]byte(t.Name()))%0x10000)
	tc := tenantCode
	if len(tc)+len(uniq) > 20 {
		tc = tc[:20-len(uniq)]
	}
	tc += uniq
	pc := personalCode
	if len(pc)+len(uniq) > 10 {
		pc = pc[:10-len(uniq)]
	}
	pc += uniq

	hash, err := bcrypt.GenerateFromPassword([]byte(password), domain.BcryptCost)
	require.NoError(t, err)

	// Insert user
	var userID string
	require.NoError(t, env.pool.QueryRow(ctx, `
		INSERT INTO users (tenant_id, name, status)
		VALUES ('00000000-0000-0000-0000-000000000001', 'Test Driver', 'active')
		RETURNING id
	`).Scan(&userID))

	// Assign driver role
	var roleID string
	require.NoError(t, env.pool.QueryRow(ctx, `SELECT id FROM roles WHERE name = 'driver'`).Scan(&roleID))
	_, err = env.pool.Exec(ctx, `
		INSERT INTO user_roles (user_id, role_id, tenant_id)
		VALUES ($1, $2, '00000000-0000-0000-0000-000000000001')
	`, userID, roleID)
	require.NoError(t, err)

	// Insert credentials
	_, err = env.pool.Exec(ctx, `
		INSERT INTO driver_credentials (user_id, tenant_id, tenant_code, personal_code, password_hash, temp_password)
		VALUES ($1, '00000000-0000-0000-0000-000000000001', $2, $3, $4, $5)
	`, userID, tc, pc, string(hash), tempPw)
	require.NoError(t, err)
	return tc, pc
}

// seedPassenger inserts a user + passenger_activation.
func seedPassenger(t *testing.T, env *testEnv) (userID, rawCode string) {
	t.Helper()
	ctx := context.Background()

	require.NoError(t, env.pool.QueryRow(ctx, `
		INSERT INTO users (tenant_id, name, status)
		VALUES ('00000000-0000-0000-0000-000000000001', 'Test Passenger', 'active')
		RETURNING id
	`).Scan(&userID))

	var roleID string
	require.NoError(t, env.pool.QueryRow(ctx, `SELECT id FROM roles WHERE name = 'passenger'`).Scan(&roleID))
	_, err := env.pool.Exec(ctx, `
		INSERT INTO user_roles (user_id, role_id, tenant_id)
		VALUES ($1, $2, '00000000-0000-0000-0000-000000000001')
	`, userID, roleID)
	require.NoError(t, err)

	// Generate activation code (unique per test for shared DB).
	rawCode = strings.ToUpper(fmt.Sprintf("%06x", crc32.ChecksumIEEE([]byte(t.Name()))%0xFFFFFF))
	hash, err := bcrypt.GenerateFromPassword([]byte(rawCode), domain.BcryptCost)
	require.NoError(t, err)

	_, err = env.pool.Exec(ctx, `
		INSERT INTO passenger_activations (user_id, tenant_id, activation_code_hash)
		VALUES ($1, '00000000-0000-0000-0000-000000000001', $2)
	`, userID, string(hash))
	require.NoError(t, err)

	return userID, rawCode
}

// ─────────────────────────────────────────────
// Tests
// ─────────────────────────────────────────────

// TestDriverLogin_HappyPath verifies the full driver login flow.
func TestDriverLogin_HappyPath(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	tc, pc := seedDriver(t, env, "TENANT01", "AB12", "senha123", false)

	resp := post(t, env.srv.URL+"/auth/driver/login", map[string]string{
		"tenant_code":   tc,
		"personal_code": pc,
		"password":      "senha123",
	}, "")
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var wrap map[string]any
	decodeBody(t, resp, &wrap)
	body := wrap["data"].(map[string]any)
	assert.NotEmpty(t, body["access_token"])
	assert.NotEmpty(t, body["refresh_token"])
	assert.False(t, body["temp_password_required"].(bool))
}

// TestDriverLogin_WrongPassword_LockoutProgression verifies RN-login-lock.
func TestDriverLogin_WrongPassword_LockoutProgression(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	tc, pc := seedDriver(t, env, "TENANT01", "AB12", "senha123", false)

	// 5 wrong attempts → temporary lock
	for i := 0; i < 5; i++ {
		resp := post(t, env.srv.URL+"/auth/driver/login", map[string]string{
			"tenant_code":   tc,
			"personal_code": pc,
			"password":      "wrong",
		}, "")
		resp.Body.Close()
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	}

	// 6th attempt should report locked (lock was set at attempt 5)
	resp := post(t, env.srv.URL+"/auth/driver/login", map[string]string{
		"tenant_code":   tc,
		"personal_code": pc,
		"password":      "wrong",
	}, "")
	defer resp.Body.Close()
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	var body map[string]any
	decodeBody(t, resp, &body)
	errBody := body["error"].(map[string]any)
	assert.Equal(t, "ACCOUNT_LOCKED", errBody["code"])
}

// TestDriverLogin_SuccessClearsExpiredLockState verifies C3: after correct password,
// failed_attempts is 0 and locked_until is NULL even when lock had expired (past timestamp).
func TestDriverLogin_SuccessClearsExpiredLockState(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	tc, pc := seedDriver(t, env, "TENANT01", "AB12", "senha123", false)

	ctx := context.Background()
	var credID uuid.UUID
	require.NoError(t, env.pool.QueryRow(ctx, `
		SELECT id FROM driver_credentials WHERE tenant_code = $1 AND personal_code = $2
	`, tc, pc).Scan(&credID))

	_, err := env.pool.Exec(ctx, `
		UPDATE driver_credentials
		SET failed_attempts = 3, locked_until = NOW() - INTERVAL '1 hour'
		WHERE id = $1
	`, credID)
	require.NoError(t, err)

	resp := post(t, env.srv.URL+"/auth/driver/login", map[string]string{
		"tenant_code":   tc,
		"personal_code": pc,
		"password":      "senha123",
	}, "")
	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)

	var attempts int
	var lockedUntil *time.Time
	require.NoError(t, env.pool.QueryRow(ctx, `
		SELECT failed_attempts, locked_until FROM driver_credentials WHERE id = $1
	`, credID).Scan(&attempts, &lockedUntil))
	assert.Equal(t, 0, attempts)
	assert.Nil(t, lockedUntil)
}

// TestDriverLogin_TempPasswordRequired verifies RN-02.11.
func TestDriverLogin_TempPasswordRequired(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	tc, pc := seedDriver(t, env, "TENANT01", "AB12", "senha123", true)

	resp := post(t, env.srv.URL+"/auth/driver/login", map[string]string{
		"tenant_code":   tc,
		"personal_code": pc,
		"password":      "senha123",
	}, "")
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var wrap map[string]any
	decodeBody(t, resp, &wrap)
	body := wrap["data"].(map[string]any)
	assert.True(t, body["temp_password_required"].(bool))
	assert.Empty(t, body["access_token"])
}

// TestDriverLogin_SuspendedTenant verifies RN-tenant-suspended.
func TestDriverLogin_SuspendedTenant(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	tc, pc := seedDriver(t, env, "TENANT01", "AB12", "senha123", false)

	// Suspend the tenant
	_, err := env.pool.Exec(context.Background(), `
		UPDATE tenants SET status = 'suspended' WHERE id = '00000000-0000-0000-0000-000000000001'
	`)
	require.NoError(t, err)

	resp := post(t, env.srv.URL+"/auth/driver/login", map[string]string{
		"tenant_code":   tc,
		"personal_code": pc,
		"password":      "senha123",
	}, "")
	defer resp.Body.Close()

	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	var body map[string]any
	decodeBody(t, resp, &body)
	errBody := body["error"].(map[string]any)
	assert.Equal(t, "TENANT_SUSPENDED", errBody["code"])
}

// TestRefreshToken_HappyPath verifies token rotation (RN-02.7).
func TestRefreshToken_HappyPath(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	tc, pc := seedDriver(t, env, "TENANT01", "AB12", "senha123", false)

	// Login to get initial tokens
	loginResp := post(t, env.srv.URL+"/auth/driver/login", map[string]string{
		"tenant_code":   tc,
		"personal_code": pc,
		"password":      "senha123",
	}, "")
	defer loginResp.Body.Close()

	var loginEnv map[string]any
	decodeBody(t, loginResp, &loginEnv)
	loginBody := loginEnv["data"].(map[string]any)
	refreshToken := loginBody["refresh_token"].(string)

	// Use refresh token to get new pair
	refreshResp := post(t, env.srv.URL+"/auth/token/refresh", map[string]string{
		"refresh_token": refreshToken,
	}, "")
	defer refreshResp.Body.Close()

	assert.Equal(t, http.StatusOK, refreshResp.StatusCode)

	var refreshEnv map[string]any
	decodeBody(t, refreshResp, &refreshEnv)
	refreshBody := refreshEnv["data"].(map[string]any)
	assert.NotEmpty(t, refreshBody["access_token"])
	assert.NotEmpty(t, refreshBody["refresh_token"])
	// New refresh token must differ from old
	assert.NotEqual(t, refreshToken, refreshBody["refresh_token"])
}

// TestRefreshToken_RevokedToken verifies RN-02.7: old token is revoked after rotation.
func TestRefreshToken_RevokedToken(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	tc, pc := seedDriver(t, env, "TENANT01", "AB12", "senha123", false)

	loginResp := post(t, env.srv.URL+"/auth/driver/login", map[string]string{
		"tenant_code":   tc,
		"personal_code": pc,
		"password":      "senha123",
	}, "")
	defer loginResp.Body.Close()

	var loginEnv map[string]any
	decodeBody(t, loginResp, &loginEnv)
	loginBody := loginEnv["data"].(map[string]any)
	oldRefreshToken := loginBody["refresh_token"].(string)

	// First refresh — succeeds and revokes old token
	refreshResp := post(t, env.srv.URL+"/auth/token/refresh", map[string]string{
		"refresh_token": oldRefreshToken,
	}, "")
	refreshResp.Body.Close()
	require.Equal(t, http.StatusOK, refreshResp.StatusCode)

	// Try to use the old (now revoked) token → must fail
	revokedResp := post(t, env.srv.URL+"/auth/token/refresh", map[string]string{
		"refresh_token": oldRefreshToken,
	}, "")
	defer revokedResp.Body.Close()

	assert.Equal(t, http.StatusUnauthorized, revokedResp.StatusCode)
}

// TestPassengerActivation_HappyPath verifies RN-02.10.
func TestPassengerActivation_HappyPath(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	userID, rawCode := seedPassenger(t, env)

	resp := post(t, env.srv.URL+"/auth/passenger/activate", map[string]string{
		"activation_code": rawCode,
	}, "")
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var wrap map[string]any
	decodeBody(t, resp, &wrap)
	body := wrap["data"].(map[string]any)
	assert.NotEmpty(t, body["access_token"])
	assert.NotEmpty(t, body["refresh_token"])

	// Verify activation_code_hash is nulled (one-time code consumed)
	var codeHash *string
	require.NoError(t, env.pool.QueryRow(context.Background(),
		`SELECT activation_code_hash FROM passenger_activations WHERE user_id = $1`, userID,
	).Scan(&codeHash))
	assert.Nil(t, codeHash)
}

// TestPassengerActivation_CodeReuse verifies RN-02.10: code is one-time.
func TestPassengerActivation_CodeReuse(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	_, rawCode := seedPassenger(t, env)
	first := post(t, env.srv.URL+"/auth/passenger/activate", map[string]string{
		"activation_code": rawCode,
	}, "")
	first.Body.Close()
	require.Equal(t, http.StatusOK, first.StatusCode)

	// Second activation with same code → must fail (hash consumed)
	second := post(t, env.srv.URL+"/auth/passenger/activate", map[string]string{
		"activation_code": rawCode,
	}, "")
	defer second.Body.Close()

	assert.Equal(t, http.StatusUnauthorized, second.StatusCode)
}

func TestPassengerActivation_AlreadyActivated(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	userID, rawCode := seedPassenger(t, env)
	ctx := context.Background()
	_, err := env.pool.Exec(ctx, `
		UPDATE passenger_activations SET activated_at = NOW() WHERE user_id = $1
	`, userID)
	require.NoError(t, err)

	resp := post(t, env.srv.URL+"/auth/passenger/activate", map[string]string{
		"activation_code": rawCode,
	}, "")
	defer resp.Body.Close()

	assert.Equal(t, http.StatusConflict, resp.StatusCode)

	var body map[string]any
	decodeBody(t, resp, &body)
	errBody := body["error"].(map[string]any)
	assert.Equal(t, "ALREADY_ACTIVATED", errBody["code"])
}

// TestLogout_RevokesToken verifies that logout invalidates the refresh token.
func TestLogout_RevokesToken(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	tc, pc := seedDriver(t, env, "TENANT01", "AB12", "senha123", false)

	loginResp := post(t, env.srv.URL+"/auth/driver/login", map[string]string{
		"tenant_code": tc, "personal_code": pc, "password": "senha123",
	}, "")
	defer loginResp.Body.Close()

	var loginEnv map[string]any
	decodeBody(t, loginResp, &loginEnv)
	loginBody := loginEnv["data"].(map[string]any)
	accessToken := loginBody["access_token"].(string)
	refreshToken := loginBody["refresh_token"].(string)

	// Logout
	logoutResp := post(t, env.srv.URL+"/auth/logout", map[string]string{
		"refresh_token": refreshToken,
	}, accessToken)
	logoutResp.Body.Close()
	assert.Equal(t, http.StatusNoContent, logoutResp.StatusCode)

	// Refresh attempt after logout → 401
	refreshResp := post(t, env.srv.URL+"/auth/token/refresh", map[string]string{
		"refresh_token": refreshToken,
	}, "")
	defer refreshResp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, refreshResp.StatusCode)
}

// TestDriverDeviceToken_Upsert verifies PUT /drivers/me/device-tokens.
func TestDriverDeviceToken_Upsert(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	tc, pc := seedDriver(t, env, "TENANT01", "AB12", "senha123", false)

	loginResp := post(t, env.srv.URL+"/auth/driver/login", map[string]string{
		"tenant_code": tc, "personal_code": pc, "password": "senha123",
	}, "")
	defer loginResp.Body.Close()

	var loginEnv map[string]any
	decodeBody(t, loginResp, &loginEnv)
	loginBody := loginEnv["data"].(map[string]any)
	accessToken := loginBody["access_token"].(string)

	resp := put(t, env.srv.URL+"/drivers/me/device-tokens", map[string]string{
		"fcm_token": "test-fcm-token-abc",
		"platform":  "android",
	}, accessToken)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusNoContent, resp.StatusCode)
}

// TestPassengerDeviceToken_Upsert verifies PUT /passengers/me/device-tokens.
func TestPassengerDeviceToken_Upsert(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	_, rawCode := seedPassenger(t, env)

	activateResp := post(t, env.srv.URL+"/auth/passenger/activate", map[string]string{
		"activation_code": rawCode,
	}, "")
	defer activateResp.Body.Close()
	assert.Equal(t, http.StatusOK, activateResp.StatusCode)

	var wrap map[string]any
	decodeBody(t, activateResp, &wrap)
	body := wrap["data"].(map[string]any)
	accessToken := body["access_token"].(string)

	resp := put(t, env.srv.URL+"/passengers/me/device-tokens", map[string]string{
		"fcm_token": "test-passenger-fcm-token",
		"platform":  "android",
	}, accessToken)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusNoContent, resp.StatusCode)
}

// TestDriverLogin_MissingFields verifies 400 on incomplete request.
func TestDriverLogin_MissingFields(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	resp := post(t, env.srv.URL+"/auth/driver/login", map[string]string{
		"tenant_code": "TENANT01",
	}, "")
	defer resp.Body.Close()

	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestCreateUser_TenantAdminCannotCreateTenantAdmin(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	uid := seedUserWithRole(t, env, &testTenantA, "tadmin-forbidden@test.com", "tenant_admin")
	tok := mintOfficeAccessToken(t, env, uid, &testTenantA, "tenant_admin")

	resp := post(t, env.srv.URL+"/api/v1/users", map[string]any{
		"name": "Escalation", "email": "bad-tenant-admin@test.com", "role_name": "tenant_admin",
	}, tok)
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)

	var body map[string]any
	decodeBody(t, resp, &body)
	errObj := body["error"].(map[string]any)
	assert.Equal(t, "FORBIDDEN_ROLE_ASSIGNMENT", errObj["code"])
}

func TestCreateUser_PlatformAdminCanCreateTenantAdmin(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	uid := seedUserWithRole(t, env, nil, "platform-admin@test.com", "platform_admin")
	tok := mintOfficeAccessToken(t, env, uid, nil, "platform_admin")

	resp := postWithHeaders(t, env.srv.URL+"/api/v1/users", map[string]any{
		"name":      "Novo tenant admin",
		"email":     "novo-tenant-admin@test.com",
		"role_name": "tenant_admin",
	}, tok, map[string]string{"X-Active-Tenant-ID": testTenantA.String()})
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	var wrap map[string]any
	decodeBody(t, resp, &wrap)
	body := wrap["data"].(map[string]any)
	assert.NotEmpty(t, body["id"])
	assert.Equal(t, "active", body["status"])
}

func TestCreateUser_TenantAdminCanCreateFinance(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	uid := seedUserWithRole(t, env, &testTenantA, "tadmin-finance@test.com", "tenant_admin")
	tok := mintOfficeAccessToken(t, env, uid, &testTenantA, "tenant_admin")

	resp := post(t, env.srv.URL+"/api/v1/users", map[string]any{
		"name": "Financeiro", "email": "finance-user@test.com", "role_name": "finance",
	}, tok)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
}

func TestCreateUser_TenantAdminCannotCreateInOtherTenant(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	ctx := context.Background()
	_, err := env.pool.Exec(ctx, `
		INSERT INTO tenants (
			id, name, legal_name, document, email, phone, slug,
			address_street, address_number, address_city, address_state, address_zip,
			lat, lng, status, timezone, ibge_municipio_id
		) VALUES (
			$1, 'Tenant B', 'B LTDA', '11222333000182', 'btenant@test.com', '+5511888888888', 'tenant-b',
			'Rua B', '200', 'São Paulo', 'SP', '01310100',
			-23.5505200, -46.6333080, 'active', 'America/Sao_Paulo', 3550308
		)
	`, testTenantB)
	require.NoError(t, err)

	uid := seedUserWithRole(t, env, &testTenantA, "tadmin-cross@test.com", "tenant_admin")
	tok := mintOfficeAccessToken(t, env, uid, &testTenantA, "tenant_admin")

	resp := post(t, env.srv.URL+"/api/v1/users", map[string]any{
		"name":      "Cross",
		"email":     "cross-tenant@test.com",
		"role_name": "viewer",
		"tenant_id": testTenantB.String(),
	}, tok)
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func TestCreateUser_DuplicateEmail409(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	uid := seedUserWithRole(t, env, &testTenantA, "tadmin-dup@test.com", "tenant_admin")
	tok := mintOfficeAccessToken(t, env, uid, &testTenantA, "tenant_admin")

	email := "duplicate-email@test.com"
	first := post(t, env.srv.URL+"/api/v1/users", map[string]any{
		"name": "First", "email": email, "role_name": "viewer",
	}, tok)
	first.Body.Close()
	require.Equal(t, http.StatusCreated, first.StatusCode)

	second := post(t, env.srv.URL+"/api/v1/users", map[string]any{
		"name": "Second", "email": email, "role_name": "operations",
	}, tok)
	defer second.Body.Close()
	require.Equal(t, http.StatusConflict, second.StatusCode)
}

func TestCreateUser_PlatformMissingTenantID400(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	uid := seedUserWithRole(t, env, nil, "platform-no-tenant@test.com", "platform_admin")
	tok := mintOfficeAccessToken(t, env, uid, nil, "platform_admin")

	resp := post(t, env.srv.URL+"/api/v1/users", map[string]any{
		"name": "X", "email": "plat-missing-tenant@test.com", "role_name": "tenant_admin",
	}, tok)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestDriverDeviceToken_MissingFields(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	tc, pc := seedDriver(t, env, "TEN01X", "AB99", "senha123", false)
	loginResp := post(t, env.srv.URL+"/auth/driver/login", map[string]string{
		"tenant_code": tc, "personal_code": pc, "password": "senha123",
	}, "")
	defer loginResp.Body.Close()
	var loginEnv map[string]any
	decodeBody(t, loginResp, &loginEnv)
	token := loginEnv["data"].(map[string]any)["access_token"].(string)

	resp := put(t, env.srv.URL+"/drivers/me/device-tokens", map[string]string{
		"fcm_token": "", "platform": "android",
	}, token)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestDriverDeviceToken_InvalidPlatform(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	tc, pc := seedDriver(t, env, "TEN02X", "AB88", "senha123", false)
	loginResp := post(t, env.srv.URL+"/auth/driver/login", map[string]string{
		"tenant_code": tc, "personal_code": pc, "password": "senha123",
	}, "")
	defer loginResp.Body.Close()
	var loginEnv map[string]any
	decodeBody(t, loginResp, &loginEnv)
	token := loginEnv["data"].(map[string]any)["access_token"].(string)

	resp := put(t, env.srv.URL+"/drivers/me/device-tokens", map[string]string{
		"fcm_token": "tok", "platform": "windows",
	}, token)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestPassengerDeviceToken_InvalidPlatform(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	_, rawCode := seedPassenger(t, env)
	activateResp := post(t, env.srv.URL+"/auth/passenger/activate", map[string]string{
		"activation_code": rawCode,
	}, "")
	defer activateResp.Body.Close()
	var wrap map[string]any
	decodeBody(t, activateResp, &wrap)
	token := wrap["data"].(map[string]any)["access_token"].(string)

	resp := put(t, env.srv.URL+"/passengers/me/device-tokens", map[string]string{
		"fcm_token": "tok", "platform": "web",
	}, token)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestOfficeChangePassword_WrongOldPassword(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	uid := seedOfficeUser(t, env, "off-wrong@test.com", "CorrectPass1", "finance", false)
	tok := mintOfficeAccessToken(t, env, uid, &testTenantA, "finance")

	resp := post(t, env.srv.URL+"/auth/office/change-password", map[string]string{
		"old_password": "wrong",
		"new_password": "NewPass9999",
	}, tok)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
}

func TestOfficeChangePassword_WeakNewPassword(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	uid := seedOfficeUser(t, env, "weak-new@test.com", "CorrectPass1", "finance", false)
	tok := mintOfficeAccessToken(t, env, uid, &testTenantA, "finance")

	resp := post(t, env.srv.URL+"/auth/office/change-password", map[string]string{
		"old_password": "CorrectPass1",
		"new_password": "short",
	}, tok)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestAdminDriverResetPassword_InvalidDriverID(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	adminID := seedUserWithRole(t, env, &testTenantA, "reset-admin@test.com", "route_manager")
	token := mintOfficeAccessToken(t, env, adminID, &testTenantA, "route_manager")

	resp := post(t, env.srv.URL+"/admin/drivers/not-a-uuid/reset-password", map[string]string{
		"new_password": "temp123456",
	}, token)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestCreateUser_InvalidJSONBody(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	uid := seedUserWithRole(t, env, &testTenantA, "bad-body@test.com", "tenant_admin")
	token := mintOfficeAccessToken(t, env, uid, &testTenantA, "tenant_admin")

	req, err := http.NewRequest(http.MethodPost, env.srv.URL+"/api/v1/users", strings.NewReader("{bad json"))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestPassengerActivate_MissingCode(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	resp := post(t, env.srv.URL+"/auth/passenger/activate", map[string]string{
		"activation_code": "",
	}, "")
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestRefreshToken_MissingToken(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	resp := post(t, env.srv.URL+"/auth/token/refresh", map[string]string{}, "")
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestDriverChangePassword_MissingFields(t *testing.T) {
	env := setupTestEnv(t)
	defer env.cleanup()

	tc, pc := seedDriver(t, env, "CHG01", "PCCH", "pass123456", false)
	loginResp := post(t, env.srv.URL+"/auth/driver/login", map[string]string{
		"tenant_code": tc, "personal_code": pc, "password": "pass123456",
	}, "")
	defer loginResp.Body.Close()
	var loginWrap map[string]any
	decodeBody(t, loginResp, &loginWrap)
	token := loginWrap["data"].(map[string]any)["access_token"].(string)

	resp := post(t, env.srv.URL+"/auth/driver/change-password", map[string]string{
		"old_password": "pass123456",
		"new_password": "",
	}, token)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}
