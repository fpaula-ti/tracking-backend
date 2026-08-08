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

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"

	identityinfra "github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
	platformintegrationtest "github.com/FlavioVilaca/tracking/internal/platform/integrationtest"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
	tenanthandler "github.com/FlavioVilaca/tracking/internal/tenant/handler"
	"github.com/FlavioVilaca/tracking/internal/tenant/infrastructure"
)

// validCNPJ is a real, mathematically valid CNPJ for testing.
const validCNPJ = "11222333000181"

// validCNPJ2 is a second valid CNPJ for multi-tenant isolation seeds.
const validCNPJ2 = "07526557000100"

func cnpjCheckDigitValue(base []int, weights []int) int {
	sum := 0
	for i, d := range base {
		sum += d * weights[i]
	}
	rem := sum % 11
	if rem < 2 {
		return 0
	}
	return 11 - rem
}

func uniqueCNPJForTest(t *testing.T, variant byte) string {
	t.Helper()
	seed := crc32.ChecksumIEEE([]byte(fmt.Sprintf("%s:%d", t.Name(), variant)))
	base := make([]int, 12)
	v := seed
	for i := 11; i >= 0; i-- {
		base[i] = int(v % 10)
		v /= 10
	}
	allSame := true
	for i := 1; i < 12; i++ {
		if base[i] != base[0] {
			allSame = false
			break
		}
	}
	if allSame {
		base[11] = (base[11] + 1) % 10
	}
	w1 := []int{5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2}
	d1 := cnpjCheckDigitValue(base, w1)
	withD1 := append(append([]int{}, base...), d1)
	w2 := []int{6, 5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2}
	d2 := cnpjCheckDigitValue(withD1, w2)
	var b strings.Builder
	for _, d := range base {
		b.WriteByte('0' + byte(d))
	}
	b.WriteByte('0' + byte(d1))
	b.WriteByte('0' + byte(d2))
	return b.String()
}

func uniqueEmailForTest(t *testing.T, local string) string {
	t.Helper()
	return fmt.Sprintf("%s-%08x@test.local", local, crc32.ChecksumIEEE([]byte(t.Name())))
}

var (
	sharedPool      *pgxpool.Pool
	sharedContainer testcontainers.Container
	sharedPermCache *identityinfra.InMemoryPermissionCache
)

func TestMain(m *testing.M) {
	ctx := context.Background()

	pool, container, err := platformintegrationtest.StartPostgresContainer(ctx)
	if err != nil {
		log.Printf("skipping tenant handler integration tests: %v", err)
		os.Exit(0)
	}
	sharedPool = pool
	sharedContainer = container

	if err := platformintegrationtest.ApplyMigrations(ctx, pool, testfixtures.MigrationPathsRelative()); err != nil {
		log.Fatalf("migrations: %v", err)
	}

	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	if err := permCache.Load(ctx); err != nil {
		log.Fatalf("permission cache: %v", err)
	}
	sharedPermCache = permCache

	code := m.Run()

	pool.Close()
	_ = container.Terminate(ctx)
	os.Exit(code)
}

// minimalCreateTenantBody returns a valid POST /tenants payload; override keys as needed per test.
func minimalCreateTenantBody(t *testing.T, overrides map[string]any) map[string]any {
	tag := fmt.Sprintf("%08x", crc32.ChecksumIEEE([]byte(t.Name())))
	b := map[string]any{
		"name": "Seed Co " + tag, "legal_name": "Seed Co Ltda " + tag,
		"document": uniqueCNPJForTest(t, 0), "email": uniqueEmailForTest(t, "seed"),
		"phone": "11999999999", "timezone": "America/Sao_Paulo",
		"ibge_municipio_id": 3550308,
		"slug":              "seed-co-" + tag,
		"destination_address": "Av. Paulista, 1000, São Paulo, SP",
		"destination_lat":     -23.5505200,
		"destination_lng":     -46.6333080,
	}
	for k, v := range overrides {
		b[k] = v
	}
	return b
}

var isolationTenantA = uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
var isolationTenantB = uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")

// authCtx describes the JWT claims the test harness stamps onto each request.
// Passing nil tenantID simulates a platform-scope user (no tenant binding).
type authCtx struct {
	role     string
	userID   uuid.UUID
	tenantID *uuid.UUID
}

func platformAdmin() authCtx {
	return authCtx{role: "platform_admin", userID: uuid.New(), tenantID: nil}
}

func tenantAdmin(tenantID uuid.UUID) authCtx {
	return authCtx{role: "tenant_admin", userID: uuid.New(), tenantID: &tenantID}
}

func makeAuthMiddleware(ac authCtx) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := platformmw.WithUserRole(r.Context(), ac.role)
			ctx = platformmw.WithUserID(ctx, ac.userID)
			if ac.tenantID != nil {
				ctx = platformmw.WithTenantID(ctx, *ac.tenantID)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func setupTestServer(t *testing.T) (*httptest.Server, *pgxpool.Pool, func()) {
	t.Helper()
	return setupTestServerAs(t, platformAdmin())
}

func setupTestServerAs(t *testing.T, ac authCtx) (*httptest.Server, *pgxpool.Pool, func()) {
	t.Helper()
	if sharedPool == nil {
		t.Skip("postgres container not available (TestMain skipped)")
	}

	pool := sharedPool
	repo := infrastructure.NewTenantRepository(pool)
	ibgeRepo := infrastructure.NewIbgeMunicipioRepository(pool)
	h := tenanthandler.New(repo, ibgeRepo, sharedPermCache, nil)

	pRead := platformmw.RequirePermission("tenant.read", sharedPermCache)
	r := chi.NewRouter()
	r.Use(makeAuthMiddleware(ac))
	r.With(pRead).Get("/api/v1/meta/brazil-timezones", h.BrazilTimezones())
	r.With(pRead).Get("/api/v1/ibge/municipios", h.ListIbgeMunicipios())
	r.Mount("/api/v1/tenants", h.Routes())
	srv := httptest.NewServer(r)

	cleanup := func() {
		srv.Close()
	}

	return srv, pool, cleanup
}

func TestCreateTenant_HappyPath(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	body := minimalCreateTenantBody(t, map[string]any{
		"name": "Transportadora Manaus", "legal_name": "Transportadora Manaus Ltda",
		"email": "contato@manaus.com", "phone": "92999991234",
		"timezone": "America/Manaus", "ibge_municipio_id": 1302603,
		"document": uniqueCNPJForTest(t, 0),
	})

	resp := doPost(t, srv.URL+"/api/v1/tenants", body)
	defer resp.Body.Close()

	require.Equal(t, http.StatusCreated, resp.StatusCode)

	var envelope map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&envelope))
	result := envelope["data"].(map[string]any)

	tenant := result["tenant"].(map[string]any)
	assert.Equal(t, "Transportadora Manaus", tenant["name"])
	assert.Equal(t, body["document"], tenant["document"])
	assert.Equal(t, "active", tenant["status"])
	assert.Equal(t, "5592999991234", tenant["phone"])

	config := result["config"].(map[string]any)
	assert.Equal(t, float64(120), config["max_route_duration_min"])
	assert.Equal(t, float64(30), config["default_arrival_buffer_min"])
}

func TestCreateTenant_DuplicateCNPJ(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	body := minimalCreateTenantBody(t,map[string]any{
		"name": "Tenant A", "legal_name": "Tenant A Ltda", "email": "a@a.com",
	})

	resp1 := doPost(t, srv.URL+"/api/v1/tenants", body)
	resp1.Body.Close()
	require.Equal(t, http.StatusCreated, resp1.StatusCode)

	body["name"] = "Tenant B"
	body["email"] = "b@b.com"
	body["legal_name"] = "Tenant B Ltda"
	body["slug"] = "tenant-b-" + fmt.Sprintf("%08x", crc32.ChecksumIEEE([]byte(t.Name()+"-b")))

	resp2 := doPost(t, srv.URL+"/api/v1/tenants", body)
	defer resp2.Body.Close()

	require.Equal(t, http.StatusConflict, resp2.StatusCode)

	var errResp map[string]any
	require.NoError(t, json.NewDecoder(resp2.Body).Decode(&errResp))
	errBody := errResp["error"].(map[string]any)
	assert.Equal(t, "DUPLICATE_DOCUMENT", errBody["code"])
}

func TestCreateTenant_DuplicateNameNormalized(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	r1 := doPost(t, srv.URL+"/api/v1/tenants", minimalCreateTenantBody(t,map[string]any{
		"name": "Manaus Express", "legal_name": "Manaus Express Ltda", "email": "a@dup.name",
	}))
	require.Equal(t, http.StatusCreated, r1.StatusCode)
	r1.Body.Close()

	r2 := doPost(t, srv.URL+"/api/v1/tenants", minimalCreateTenantBody(t,map[string]any{
		"name": "  manaus express  ", "legal_name": "Outra Razão Social Ltda", "email": "b@dup.name",
		"document": uniqueCNPJForTest(t, 2),
		"slug":     "manaus-express-b-" + fmt.Sprintf("%08x", crc32.ChecksumIEEE([]byte(t.Name()+"-b"))),
	}))
	defer r2.Body.Close()
	assert.Equal(t, http.StatusConflict, r2.StatusCode)
}

func TestCreateTenant_DuplicateLegalNameNormalized(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	r1 := doPost(t, srv.URL+"/api/v1/tenants", minimalCreateTenantBody(t,map[string]any{
		"name": "Empresa A", "legal_name": "HoldCo Única Ltda", "email": "a@dup.legal",
	}))
	require.Equal(t, http.StatusCreated, r1.StatusCode)
	r1.Body.Close()

	r2 := doPost(t, srv.URL+"/api/v1/tenants", minimalCreateTenantBody(t,map[string]any{
		"name": "Empresa B", "legal_name": "  holdco única ltda  ", "email": "b@dup.legal",
		"document": uniqueCNPJForTest(t, 2),
		"slug":     "empresa-b-" + fmt.Sprintf("%08x", crc32.ChecksumIEEE([]byte(t.Name()+"-b"))),
	}))
	defer r2.Body.Close()
	assert.Equal(t, http.StatusConflict, r2.StatusCode)
}

func TestUpdateTenant_DuplicateNameFromAnotherTenant(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	r1 := doPost(t, srv.URL+"/api/v1/tenants", minimalCreateTenantBody(t,map[string]any{
		"name": "Primeira Frota", "legal_name": "Primeira Frota Ltda", "email": "1@dup.put",
	}))
	require.Equal(t, http.StatusCreated, r1.StatusCode)
	r1.Body.Close()

	r2 := doPost(t, srv.URL+"/api/v1/tenants", minimalCreateTenantBody(t,map[string]any{
		"name": "Segunda Frota", "legal_name": "Segunda Frota Ltda", "email": "2@dup.put",
		"document": uniqueCNPJForTest(t, 2),
		"slug":     "segunda-frota-" + fmt.Sprintf("%08x", crc32.ChecksumIEEE([]byte(t.Name()+"-2"))),
	}))
	require.Equal(t, http.StatusCreated, r2.StatusCode)
	var e2 map[string]any
	require.NoError(t, json.NewDecoder(r2.Body).Decode(&e2))
	r2.Body.Close()
	id2 := e2["data"].(map[string]any)["tenant"].(map[string]any)["id"].(string)

	putBody := map[string]any{
		"name": "Primeira Frota", "legal_name": "Segunda Frota Ltda", "email": "2@dup.put",
		"phone": "11987654321", "timezone": "America/Sao_Paulo",
		"ibge_municipio_id":   1302603,
		"destination_address": "Av. Paulista, 1000, São Paulo, SP",
		"destination_lat":     -23.5505200,
		"destination_lng":     -46.6333080,
	}
	resp := doPut(t, fmt.Sprintf("%s/api/v1/tenants/%s", srv.URL, id2), putBody)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusConflict, resp.StatusCode)
}

func TestCreateTenant_InvalidCNPJ(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	body := minimalCreateTenantBody(t,map[string]any{
		"name": "Invalid", "legal_name": "Invalid Ltda",
		"document": "00000000000000", // all-same digits
		"email":    "x@x.com",
	})

	resp := doPost(t, srv.URL+"/api/v1/tenants", body)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestCreateTenant_InvalidPhone(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	body := minimalCreateTenantBody(t,map[string]any{
		"name": "Tel", "legal_name": "Tel Ltda", "email": "tel@x.com", "phone": "123",
	})

	resp := doPost(t, srv.URL+"/api/v1/tenants", body)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestCreateTenant_InvalidTimezone(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	body := minimalCreateTenantBody(t,map[string]any{
		"name": "TZ Test", "legal_name": "TZ Test Ltda", "email": "tz@x.com",
		"timezone": "NotATimezone",
	})

	resp := doPost(t, srv.URL+"/api/v1/tenants", body)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
}

func TestCreateTenant_TimezoneOutsideBrazilAllowlist(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	body := minimalCreateTenantBody(t,map[string]any{
		"name": "TZ EU", "legal_name": "TZ EU Ltda", "email": "tzeu@x.com",
		"timezone": "Europe/Lisbon",
	})

	resp := doPost(t, srv.URL+"/api/v1/tenants", body)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
}

func TestCreateTenant_UnknownIbgeMunicipio(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	body := minimalCreateTenantBody(t,map[string]any{
		"name": "Bad IBGE", "legal_name": "Bad IBGE Ltda", "email": "ibge@x.com",
		"ibge_municipio_id": 99999999,
	})

	resp := doPost(t, srv.URL+"/api/v1/tenants", body)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestMetaBrazilTimezones_OK(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	resp, err := http.Get(srv.URL + "/api/v1/meta/brazil-timezones") //nolint:noctx
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var env map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
	data := env["data"].([]any)
	assert.GreaterOrEqual(t, len(data), 4)
	first := data[0].(map[string]any)
	assert.Contains(t, first, "id")
	assert.Contains(t, first, "label_pt")
}

func TestIbgeMunicipios_InvalidUF(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	resp, err := http.Get(srv.URL + "/api/v1/ibge/municipios?uf=ZZ") //nolint:noctx
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestIbgeMunicipios_SP_OK(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	resp, err := http.Get(srv.URL + "/api/v1/ibge/municipios?uf=SP") //nolint:noctx
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var env map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
	data := env["data"].([]any)
	assert.Greater(t, len(data), 100)
}

func TestCreateTenant_MissingRequiredFields(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	resp := doPost(t, srv.URL+"/api/v1/tenants", map[string]any{})
	defer resp.Body.Close()

	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestGetTenant_NotFound(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	resp, err := http.Get(srv.URL + "/api/v1/tenants/00000000-0000-0000-0000-000000000000")
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestUpdateTenantStatus_SuspendAndReactivate(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	// Create tenant.
	body := minimalCreateTenantBody(t,map[string]any{
		"name": "Status Test", "legal_name": "Status Test Ltda", "email": "s@s.com",
	})
	createResp := doPost(t, srv.URL+"/api/v1/tenants", body)
	require.Equal(t, http.StatusCreated, createResp.StatusCode)

	var createdEnv map[string]any
	require.NoError(t, json.NewDecoder(createResp.Body).Decode(&createdEnv))
	createResp.Body.Close()
	created := createdEnv["data"].(map[string]any)
	tenantID := created["tenant"].(map[string]any)["id"].(string)

	// Suspend.
	patchResp := doPatch(t, fmt.Sprintf("%s/api/v1/tenants/%s/status", srv.URL, tenantID),
		map[string]any{"status": "suspended"})
	patchResp.Body.Close()
	assert.Equal(t, http.StatusOK, patchResp.StatusCode)

	// Verify suspended.
	getResp, err := http.Get(fmt.Sprintf("%s/api/v1/tenants/%s", srv.URL, tenantID))
	require.NoError(t, err)
	var getEnv map[string]any
	require.NoError(t, json.NewDecoder(getResp.Body).Decode(&getEnv))
	getResp.Body.Close()
	tenant := getEnv["data"].(map[string]any)
	assert.Equal(t, "suspended", tenant["status"])

	// Reactivate.
	patchResp2 := doPatch(t, fmt.Sprintf("%s/api/v1/tenants/%s/status", srv.URL, tenantID),
		map[string]any{"status": "active"})
	patchResp2.Body.Close()
	assert.Equal(t, http.StatusOK, patchResp2.StatusCode)
}

func TestUpdateTenantStatus_InvalidEnum_Returns422(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	body := minimalCreateTenantBody(t,map[string]any{
		"name": "Bad Status Co", "legal_name": "Bad Status Ltda", "email": "bad@bad.com",
	})
	createResp := doPost(t, srv.URL+"/api/v1/tenants", body)
	require.Equal(t, http.StatusCreated, createResp.StatusCode)
	var createdEnv map[string]any
	require.NoError(t, json.NewDecoder(createResp.Body).Decode(&createdEnv))
	createResp.Body.Close()
	created := createdEnv["data"].(map[string]any)
	tenantID := created["tenant"].(map[string]any)["id"].(string)

	resp := doPatch(t, fmt.Sprintf("%s/api/v1/tenants/%s/status", srv.URL, tenantID),
		map[string]any{"status": "bogus"})
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)

	var errBody map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&errBody))
	errObj := errBody["error"].(map[string]any)
	assert.Equal(t, "INVALID_TENANT_STATUS", errObj["code"])
	assert.Contains(t, errObj["message"], "invalid tenant status")
	details := errObj["details"].(map[string]any)
	allowed := details["allowed"].([]any)
	require.Len(t, allowed, 2)
}

func TestDeleteTenant_MethodNotAllowed(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	req, err := http.NewRequest(http.MethodDelete,
		srv.URL+"/api/v1/tenants/00000000-0000-0000-0000-000000000001", nil)
	require.NoError(t, err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode)
	var errEnv map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&errEnv))
	errObj := errEnv["error"].(map[string]any)
	assert.Equal(t, "METHOD_NOT_ALLOWED", errObj["code"])
}

func TestUpdateConfig_RangeValidation(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	// Create tenant.
	body := minimalCreateTenantBody(t,map[string]any{
		"name": "Config Test", "legal_name": "Config Test Ltda", "email": "c@c.com",
	})
	createResp := doPost(t, srv.URL+"/api/v1/tenants", body)
	require.Equal(t, http.StatusCreated, createResp.StatusCode)

	var createdEnv map[string]any
	require.NoError(t, json.NewDecoder(createResp.Body).Decode(&createdEnv))
	createResp.Body.Close()
	created := createdEnv["data"].(map[string]any)
	tenantID := created["tenant"].(map[string]any)["id"].(string)

	// max_route_duration_min = 600 → out of range [30, 480].
	configBody := map[string]any{
		"max_route_duration_min":     600, // invalid
		"default_arrival_buffer_min": 30,
		"min_stop_distance_m":        100,
		"gps_interval_route_s":       10,
		"gps_interval_idle_s":        30,
	}
	configResp := doPut(t, fmt.Sprintf("%s/api/v1/tenants/%s/config", srv.URL, tenantID), configBody)
	defer configResp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, configResp.StatusCode)
}

func TestListTenants_PlatformAdmin_ReturnsPaginatedList(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	r1 := doPost(t, srv.URL+"/api/v1/tenants", minimalCreateTenantBody(t,map[string]any{
		"name": "List A", "legal_name": "List A Ltda", "email": "lista@x.com",
	}))
	require.Equal(t, http.StatusCreated, r1.StatusCode)
	r1.Body.Close()

	resp, err := http.Get(srv.URL + "/api/v1/tenants?page=1&per_page=10") //nolint:noctx
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var result map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
	items := result["data"].([]any)
	assert.GreaterOrEqual(t, len(items), 1)
	pagination := result["pagination"].(map[string]any)
	assert.Equal(t, float64(1), pagination["page"])
}

func TestListTenants_InvalidStatusFilter_Returns400(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	resp, err := http.Get(srv.URL + "/api/v1/tenants?status=invalid") //nolint:noctx
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestGetTenantConfig_NotFound_Returns404(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	resp, err := http.Get(fmt.Sprintf("%s/api/v1/tenants/%s/config", srv.URL, uuid.New())) //nolint:noctx
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestGetTenantConfig_OK(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	createResp := doPost(t, srv.URL+"/api/v1/tenants", minimalCreateTenantBody(t,map[string]any{
		"name": "Cfg Read", "legal_name": "Cfg Read Ltda", "email": "cfg@x.com",
	}))
	require.Equal(t, http.StatusCreated, createResp.StatusCode)
	var createdEnv map[string]any
	require.NoError(t, json.NewDecoder(createResp.Body).Decode(&createdEnv))
	createResp.Body.Close()
	tenantID := createdEnv["data"].(map[string]any)["tenant"].(map[string]any)["id"].(string)

	resp, err := http.Get(fmt.Sprintf("%s/api/v1/tenants/%s/config", srv.URL, tenantID)) //nolint:noctx
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var envelope map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&envelope))
	cfg := envelope["data"].(map[string]any)
	assert.Equal(t, float64(120), cfg["max_route_duration_min"])
}

func TestUpdateTenantConfig_HappyPath(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	createResp := doPost(t, srv.URL+"/api/v1/tenants", minimalCreateTenantBody(t,map[string]any{
		"name": "Cfg Write", "legal_name": "Cfg Write Ltda", "email": "cfgw@x.com",
	}))
	require.Equal(t, http.StatusCreated, createResp.StatusCode)
	var createdEnv map[string]any
	require.NoError(t, json.NewDecoder(createResp.Body).Decode(&createdEnv))
	createResp.Body.Close()
	tenantID := createdEnv["data"].(map[string]any)["tenant"].(map[string]any)["id"].(string)

	configBody := map[string]any{
		"max_route_duration_min":     180,
		"default_arrival_buffer_min": 45,
		"min_stop_distance_m":        200,
		"gps_interval_route_s":       15,
		"gps_interval_idle_s":        40,
	}
	configResp := doPut(t, fmt.Sprintf("%s/api/v1/tenants/%s/config", srv.URL, tenantID), configBody)
	defer configResp.Body.Close()
	require.Equal(t, http.StatusOK, configResp.StatusCode)

	var envelope map[string]any
	require.NoError(t, json.NewDecoder(configResp.Body).Decode(&envelope))
	cfg := envelope["data"].(map[string]any)
	assert.Equal(t, float64(180), cfg["max_route_duration_min"])
}

func TestUpdateTenant_HappyPath(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	createResp := doPost(t, srv.URL+"/api/v1/tenants", minimalCreateTenantBody(t,map[string]any{
		"name": "Before", "legal_name": "Before Ltda", "email": "before@x.com",
	}))
	require.Equal(t, http.StatusCreated, createResp.StatusCode)
	var createdEnv map[string]any
	require.NoError(t, json.NewDecoder(createResp.Body).Decode(&createdEnv))
	createResp.Body.Close()
	tenantID := createdEnv["data"].(map[string]any)["tenant"].(map[string]any)["id"].(string)

	putBody := map[string]any{
		"name": "After", "legal_name": "After Ltda", "email": "after@x.com",
		"phone": "11987654321", "timezone": "America/Manaus",
		"ibge_municipio_id": 1302603,
		"destination_address": "Av. Constantino Nery, 5000, Manaus, AM",
		"destination_lat":     -3.1190275,
		"destination_lng":     -60.0217314,
	}
	resp := doPut(t, fmt.Sprintf("%s/api/v1/tenants/%s", srv.URL, tenantID), putBody)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var envelope map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&envelope))
	tenant := envelope["data"].(map[string]any)
	assert.Equal(t, "After", tenant["name"])
	assert.Equal(t, "after@x.com", tenant["email"])
}

// ── RBAC per verb (RN-01.1) ───────────────────────────────────────

// tenant_admin cannot create new tenants — platform scope is required.
func TestCreateTenant_TenantAdmin_Forbidden(t *testing.T) {
	someTenant := uuid.New()
	srv, _, cleanup := setupTestServerAs(t, tenantAdmin(someTenant))
	defer cleanup()

	body := minimalCreateTenantBody(t,map[string]any{
		"name": "Rogue", "legal_name": "Rogue Ltda", "email": "r@r.com",
	})
	resp := doPost(t, srv.URL+"/api/v1/tenants", body)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
}

// tenant_admin cannot list all tenants — platform scope is required.
func TestListTenants_TenantAdmin_Forbidden(t *testing.T) {
	someTenant := uuid.New()
	srv, _, cleanup := setupTestServerAs(t, tenantAdmin(someTenant))
	defer cleanup()

	resp, err := http.Get(srv.URL + "/api/v1/tenants")
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
}

// tenant_admin cannot suspend any tenant — platform scope is required.
func TestUpdateTenantStatus_TenantAdmin_Forbidden(t *testing.T) {
	someTenant := uuid.New()
	srv, _, cleanup := setupTestServerAs(t, tenantAdmin(someTenant))
	defer cleanup()

	url := fmt.Sprintf("%s/api/v1/tenants/%s/status", srv.URL, someTenant)
	resp := doPatch(t, url, map[string]any{"status": "suspended"})
	defer resp.Body.Close()

	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
}

// tenant_admin reading its own tenant succeeds, reading a foreign one is 403.
func TestGetTenant_TenantAdmin_OwnershipEnforced(t *testing.T) {
	// First, create a tenant using a platform_admin session.
	platSrv, pool, platCleanup := setupTestServer(t)
	body := minimalCreateTenantBody(t,map[string]any{
		"name": "Owned", "legal_name": "Owned Ltda", "email": "o@o.com",
	})
	createResp := doPost(t, platSrv.URL+"/api/v1/tenants", body)
	require.Equal(t, http.StatusCreated, createResp.StatusCode)
	var createdEnv map[string]any
	require.NoError(t, json.NewDecoder(createResp.Body).Decode(&createdEnv))
	createResp.Body.Close()
	created := createdEnv["data"].(map[string]any)
	ownID, err := uuid.Parse(created["tenant"].(map[string]any)["id"].(string))
	require.NoError(t, err)
	platCleanup()
	_ = pool

	// Now spin up a tenant_admin server that has ownID as its tenant.
	srv, pool2, cleanup := setupTestServerAs(t, tenantAdmin(ownID))
	defer cleanup()

	// Seed the same tenant directly (new container = fresh DB).
	_, err = pool2.Exec(context.Background(),
		`INSERT INTO tenants (id, name, legal_name, document, email, phone, slug,
		 destination_address, destination_lat, destination_lng, status, timezone, ibge_municipio_id)
		 VALUES ($1, 'Owned', 'Owned Ltda', $2, 'o@o.com', '5511999999999', 'owned-fixture',
		 'Av. Paulista, 1000, São Paulo, SP', -23.5505200, -46.6333080,
		 'active', 'America/Sao_Paulo', 3550308)
		 ON CONFLICT (id) DO NOTHING`,
		ownID, uniqueCNPJForTest(t, 0),
	)
	require.NoError(t, err)

	// Own tenant → 200.
	resp, err := http.Get(fmt.Sprintf("%s/api/v1/tenants/%s", srv.URL, ownID))
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	// Foreign tenant → 403 (path doesn't match context tenant).
	foreignID := uuid.New()
	resp2, err := http.Get(fmt.Sprintf("%s/api/v1/tenants/%s", srv.URL, foreignID))
	require.NoError(t, err)
	resp2.Body.Close()
	assert.Equal(t, http.StatusForbidden, resp2.StatusCode)
}

func insertTenantWithConfig(t *testing.T, pool *pgxpool.Pool, id uuid.UUID, name, document, email string) {
	t.Helper()
	ctx := context.Background()
	_, err := pool.Exec(ctx, `
		INSERT INTO tenants (id, name, legal_name, document, email, phone, slug,
		 destination_address, destination_lat, destination_lng, status, timezone, ibge_municipio_id)
		VALUES ($1, $2, $3, $4, $5, '5511999999999', $6,
		 'Av. Paulista, 1000, São Paulo, SP', -23.5505200, -46.6333080,
		 'active', 'America/Sao_Paulo', 3550308)
		ON CONFLICT (id) DO NOTHING`,
		id, name, name+" LTDA", document, email, fmt.Sprintf("tenant-%s", id.String()[:8]),
	)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO tenant_configs (tenant_id, max_route_duration_min, default_arrival_buffer_min, min_stop_distance_m, gps_interval_route_s, gps_interval_idle_s)
		VALUES ($1, 120, 30, 100, 10, 30)
		ON CONFLICT (tenant_id) DO NOTHING`,
		id,
	)
	require.NoError(t, err)
}

// TestTenantIsolation_ForeignTenantForbidden (C4 / RN-01.9): tenant_admin of T_A cannot read or mutate T_B.
func TestTenantIsolation_ForeignTenantForbidden(t *testing.T) {
	srv, pool, cleanup := setupTestServerAs(t, tenantAdmin(isolationTenantA))
	defer cleanup()

	insertTenantWithConfig(t, pool, isolationTenantA, "Tenant A", uniqueCNPJForTest(t, 1), "a-isolation@test.com")
	insertTenantWithConfig(t, pool, isolationTenantB, "Tenant B", uniqueCNPJForTest(t, 2), "b-isolation@test.com")

	assert403 := func(method, url string, body any) {
		t.Helper()
		var resp *http.Response
		var err error
		switch method {
		case http.MethodGet:
			resp, err = http.Get(url) //nolint:noctx
		case http.MethodPut:
			resp = doPut(t, url, body)
		case http.MethodPatch:
			resp = doPatch(t, url, body)
		default:
			t.Fatalf("unsupported method %s", method)
		}
		require.NoError(t, err)
		resp.Body.Close()
		assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	}

	base := srv.URL + "/api/v1/tenants"
	tb := isolationTenantB.String()

	assert403(http.MethodGet, base+"/"+tb, nil)

	putBody := map[string]any{
		"name": "X", "legal_name": "X LTDA", "email": "x@x.com", "phone": "+5511999999999",
		"timezone": "America/Sao_Paulo", "ibge_municipio_id": 3550308,
		"destination_address": "Av. Paulista, 1000, São Paulo, SP",
		"destination_lat":     -23.5505200,
		"destination_lng":     -46.6333080,
	}
	assert403(http.MethodPut, base+"/"+tb, putBody)

	getCfgURL := fmt.Sprintf("%s/%s/config", base, tb)
	assert403(http.MethodGet, getCfgURL, nil)

	cfgBody := map[string]any{
		"max_route_duration_min": 120, "default_arrival_buffer_min": 30, "min_stop_distance_m": 100,
		"gps_interval_route_s": 10, "gps_interval_idle_s": 30,
	}
	assert403(http.MethodPut, getCfgURL, cfgBody)

	assert403(http.MethodPatch, fmt.Sprintf("%s/%s/status", base, tb), map[string]any{"status": "suspended"})
	// Status change is platform-only even for the admin's own tenant (RN-01.1).
	assert403(http.MethodPatch, fmt.Sprintf("%s/%s/status", base, isolationTenantA.String()), map[string]any{"status": "suspended"})

	listResp, err := http.Get(base) //nolint:noctx
	require.NoError(t, err)
	listResp.Body.Close()
	assert.Equal(t, http.StatusForbidden, listResp.StatusCode)

	// Own tenant remains readable.
	ownResp, err := http.Get(base + "/" + isolationTenantA.String()) //nolint:noctx
	require.NoError(t, err)
	defer ownResp.Body.Close()
	assert.Equal(t, http.StatusOK, ownResp.StatusCode)
}

// TestTenantIsolation_PlatformAdminCanAccessAny (C4): platform_admin can read any tenant.
func TestTenantIsolation_PlatformAdminCanAccessAny(t *testing.T) {
	srv, pool, cleanup := setupTestServer(t)
	defer cleanup()

	insertTenantWithConfig(t, pool, isolationTenantA, "Tenant A", uniqueCNPJForTest(t, 1), "a-plat@test.com")
	insertTenantWithConfig(t, pool, isolationTenantB, "Tenant B", uniqueCNPJForTest(t, 2), "b-plat@test.com")

	for _, id := range []uuid.UUID{isolationTenantA, isolationTenantB} {
		resp, err := http.Get(fmt.Sprintf("%s/api/v1/tenants/%s", srv.URL, id)) //nolint:noctx
		require.NoError(t, err)
		resp.Body.Close()
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	}
}

// ── HTTP helpers ───────────────────────────────────────────────

func doPost(t *testing.T, url string, body any) *http.Response {
	t.Helper()
	b, err := json.Marshal(body)
	require.NoError(t, err)
	resp, err := http.Post(url, "application/json", bytes.NewReader(b)) //nolint:noctx
	require.NoError(t, err)
	return resp
}

func doPatch(t *testing.T, url string, body any) *http.Response {
	t.Helper()
	b, err := json.Marshal(body)
	require.NoError(t, err)
	req, err := http.NewRequest(http.MethodPatch, url, bytes.NewReader(b))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func doPut(t *testing.T, url string, body any) *http.Response {
	t.Helper()
	b, err := json.Marshal(body)
	require.NoError(t, err)
	req, err := http.NewRequest(http.MethodPut, url, bytes.NewReader(b))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}
