//go:build integration

package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"

	identityinfra "github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
	platformintegrationtest "github.com/FlavioVilaca/tracking/internal/platform/integrationtest"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	vehicledomain "github.com/FlavioVilaca/tracking/internal/vehicle/domain"
	vehiclehandler "github.com/FlavioVilaca/tracking/internal/vehicle/handler"
	vehicleinfra "github.com/FlavioVilaca/tracking/internal/vehicle/infrastructure"
)

var (
	sharedPool        *pgxpool.Pool
	sharedPermCache   *identityinfra.InMemoryPermissionCache
	sharedContainer   testcontainers.Container
	tenantCNPJCounter int64
	plateCounter      int32
)

var vehicleMigrations = []string{
	"../../../db/migrations/0001_create_tenants.up.sql",
	"../../../db/migrations/0002_create_auth_tables.up.sql",
	"../../../db/migrations/0003_create_credentials_tables.up.sql",
	"../../../db/migrations/0004_create_device_token_tables.up.sql",
	"../../../db/migrations/0005_create_clients_tables.up.sql",
	"../../../db/migrations/0006_create_vehicles_tables.up.sql",
	"../../../db/migrations/0007_create_drivers_tables.up.sql",
	"../../../db/migrations/0008_create_routes_tables.up.sql",
	"../../../db/migrations/0038_motor_contract_vehicle.up.sql",
}

func TestMain(m *testing.M) {
	ctx := context.Background()

	pool, container, err := platformintegrationtest.StartPostgresContainer(ctx)
	if err != nil {
		log.Printf("skipping vehicle handler integration tests: %v", err)
		os.Exit(0)
	}
	sharedContainer = container

	if err := platformintegrationtest.ApplyMigrations(ctx, pool, vehicleMigrations); err != nil {
		pool.Close()
		_ = container.Terminate(ctx)
		log.Fatalf("migrations: %v", err)
	}

	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	if err := permCache.Load(ctx); err != nil {
		pool.Close()
		_ = container.Terminate(ctx)
		log.Fatalf("permission cache: %v", err)
	}

	sharedPool = pool
	sharedPermCache = permCache

	code := m.Run()

	pool.Close()
	_ = container.Terminate(ctx)
	os.Exit(code)
}

type harness struct {
	t       *testing.T
	srv     *httptest.Server
	tenant  uuid.UUID
	user    uuid.UUID
	handler *vehiclehandler.VehicleHandler
}

func freshTenantCNPJ() string {
	n := atomic.AddInt64(&tenantCNPJCounter, 1)
	return fmt.Sprintf("99%012d", n)
}

func freshPlate() string {
	n := atomic.AddInt32(&plateCounter, 1)
	return fmt.Sprintf("ABC%04d", n%10000)
}

func seedTenant(t *testing.T, name, cnpj string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := sharedPool.Exec(context.Background(),
		`INSERT INTO tenants (id, name, legal_name, document, email, status, timezone)
		 VALUES ($1, $2, $2, $3, $4, 'active', 'America/Sao_Paulo')`,
		id, name, cnpj, fmt.Sprintf("%s+%s@test.com", name, id),
	)
	require.NoError(t, err)
	return id
}

func seedUser(t *testing.T, tenantID uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := sharedPool.Exec(context.Background(),
		`INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,$3,$4,'active')`,
		id, tenantID, "Test User", fmt.Sprintf("user-%s@test.com", id),
	)
	require.NoError(t, err)
	return id
}

func makeAuthMiddleware(tenantID, userID uuid.UUID, role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := middleware.WithTenantID(r.Context(), tenantID)
			ctx = middleware.WithUserID(ctx, userID)
			ctx = middleware.WithUserRole(ctx, role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func newHarness(t *testing.T, role string) *harness {
	t.Helper()
	if sharedPool == nil {
		t.Skip("postgres container not available (TestMain skipped)")
	}
	tenantID := seedTenant(t, "veh-"+role, freshTenantCNPJ())
	userID := seedUser(t, tenantID)
	return newHarnessForTenant(t, tenantID, userID, role)
}

func newHarnessForTenant(t *testing.T, tenantID, userID uuid.UUID, role string) *harness {
	t.Helper()
	repo := vehicleinfra.NewRepository(sharedPool)
	h := vehiclehandler.New(repo, sharedPermCache)

	r := chi.NewRouter()
	r.Use(makeAuthMiddleware(tenantID, userID, role))
	r.Mount("/api/v1/vehicles", h.Routes())

	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)

	return &harness{
		t:       t,
		srv:     srv,
		tenant:  tenantID,
		user:    userID,
		handler: h,
	}
}

func (h *harness) URL(path string) string { return h.srv.URL + path }

func doJSON(t *testing.T, method, url string, body any) *http.Response {
	t.Helper()
	var rd io.Reader = http.NoBody
	if body != nil {
		b, err := json.Marshal(body)
		require.NoError(t, err)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, rd)
	require.NoError(t, err)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func decodeData(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()
	var env map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
	d, ok := env["data"]
	require.True(t, ok, "response missing data: %v", env)
	m, ok := d.(map[string]any)
	require.True(t, ok, "data is not object: %T", d)
	return m
}

func decodePaginatedBody(t *testing.T, resp *http.Response) (items []any, pagination map[string]any) {
	t.Helper()
	var result map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
	items, ok := result["data"].([]any)
	require.True(t, ok, "data is not list: %T", result["data"])
	pagination, ok = result["pagination"].(map[string]any)
	require.True(t, ok, "missing pagination: %v", result)
	return items, pagination
}

func decodeDataList(t *testing.T, resp *http.Response) []any {
	t.Helper()
	var env map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
	d, ok := env["data"]
	require.True(t, ok, "missing data: %v", env)
	arr, ok := d.([]any)
	require.True(t, ok, "data is not list: %T", d)
	return arr
}

func decodeErrorCode(t *testing.T, resp *http.Response) string {
	t.Helper()
	var env map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
	errObj, ok := env["error"].(map[string]any)
	require.True(t, ok, "missing error: %v", env)
	code, _ := errObj["code"].(string)
	return code
}

func (h *harness) createVehicle(plate string, capacity int) string {
	h.t.Helper()
	body := map[string]any{"license_plate": plate, "passenger_capacity": capacity}
	resp := doJSON(h.t, http.MethodPost, h.URL("/api/v1/vehicles"), body)
	defer resp.Body.Close()
	require.Equalf(h.t, http.StatusCreated, resp.StatusCode, "create vehicle %s", plate)
	return decodeData(h.t, resp)["id"].(string)
}

func seedVehicleRow(t *testing.T, tenantID uuid.UUID, licensePlate string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := sharedPool.Exec(context.Background(),
		`INSERT INTO vehicles (id, tenant_id, license_plate, passenger_capacity, status)
		 VALUES ($1, $2, $3, 10, 'active')`,
		id, tenantID, licensePlate,
	)
	require.NoError(t, err)
	return id
}

// ─── Create / RBAC ───────────────────────────────────────────────────────────

func TestCreateVehicle_HappyPath_BootstrapHistory(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	plate := freshPlate()

	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles"), map[string]any{
		"license_plate": plate, "passenger_capacity": 42,
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	created := decodeData(t, resp)
	vid := uuid.MustParse(created["id"].(string))

	var n int64
	err := sharedPool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM vehicle_status_changes WHERE vehicle_id = $1 AND from_status IS NULL AND to_status = 'active'`,
		vid).Scan(&n)
	require.NoError(t, err)
	assert.EqualValues(t, 1, n)
}

func TestCreateVehicle_WithOptionalFields(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	plate := freshPlate()

	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles"), map[string]any{
		"license_plate": plate, "passenger_capacity": 42,
		"brand": "Volvo", "model": "B270R", "manufacture_year": 2019,
		"vehicle_category": "onibus", "notes": "new asset",
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	data := decodeData(t, resp)
	assert.Equal(t, float64(2019), data["manufacture_year"])
	assert.Equal(t, "onibus", data["vehicle_category"])
}

func TestCreateVehicle_DuplicatePlateSameTenant(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	plate := freshPlate()
	body := map[string]any{"license_plate": plate, "passenger_capacity": 10}

	r1 := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles"), body)
	r1.Body.Close()
	require.Equal(t, http.StatusCreated, r1.StatusCode)

	r2 := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles"), body)
	defer r2.Body.Close()
	require.Equal(t, http.StatusConflict, r2.StatusCode)
}

func TestCreateVehicle_DuplicatePlateOtherTenantAllowed(t *testing.T) {
	tenantA := seedTenant(t, "T1", freshTenantCNPJ())
	userA := seedUser(t, tenantA)
	tenantB := seedTenant(t, "T2", freshTenantCNPJ())
	userB := seedUser(t, tenantB)

	a := newHarnessForTenant(t, tenantA, userA, "tenant_admin")
	b := newHarnessForTenant(t, tenantB, userB, "tenant_admin")

	plate := freshPlate()
	body := map[string]any{"license_plate": plate, "passenger_capacity": 20}

	resp1 := doJSON(t, http.MethodPost, a.URL("/api/v1/vehicles"), body)
	resp1.Body.Close()
	require.Equal(t, http.StatusCreated, resp1.StatusCode)

	resp2 := doJSON(t, http.MethodPost, b.URL("/api/v1/vehicles"), body)
	defer resp2.Body.Close()
	require.Equal(t, http.StatusCreated, resp2.StatusCode)
}

func TestCreateVehicle_RouteManagerForbidden(t *testing.T) {
	h := newHarness(t, "route_manager")
	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles"), map[string]any{
		"license_plate": freshPlate(), "passenger_capacity": 10,
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func TestCreateVehicle_FinanceForbidden(t *testing.T) {
	h := newHarness(t, "finance")
	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles"), map[string]any{
		"license_plate": freshPlate(), "passenger_capacity": 10,
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func TestCreateVehicle_ViewerRBAC_Forbidden(t *testing.T) {
	h := newHarness(t, "viewer")
	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles"), map[string]any{
		"license_plate": freshPlate(), "passenger_capacity": 10,
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
	assert.Equal(t, "FORBIDDEN", decodeErrorCode(t, resp))
}

func TestCreateVehicle_RouteManagerRBAC_Forbidden(t *testing.T) {
	h := newHarness(t, "route_manager")
	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles"), map[string]any{
		"license_plate": freshPlate(), "passenger_capacity": 10,
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
	assert.Equal(t, "FORBIDDEN", decodeErrorCode(t, resp))
}

func TestInvalidPlate(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles"), map[string]any{
		"license_plate": "INVALID", "passenger_capacity": 10,
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

// ─── List / Get / Update ─────────────────────────────────────────────────────

func TestListVehicles_PaginatedAndStatusFilter(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	activeID := h.createVehicle(freshPlate(), 10)
	inactiveID := h.createVehicle(freshPlate(), 12)

	patch := doJSON(t, http.MethodPatch, h.URL("/api/v1/vehicles/"+inactiveID+"/status"),
		map[string]any{"status": "inactive"})
	patch.Body.Close()
	require.Equal(t, http.StatusOK, patch.StatusCode)

	resp := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles?status=active&page=1&per_page=20"), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	items, meta := decodePaginatedBody(t, resp)
	assert.GreaterOrEqual(t, len(items), 1)
	assert.GreaterOrEqual(t, meta["total"].(float64), float64(1))

	ids := make([]string, 0, len(items))
	for _, raw := range items {
		ids = append(ids, raw.(map[string]any)["id"].(string))
	}
	assert.Contains(t, ids, activeID)
	assert.NotContains(t, ids, inactiveID)
}

func TestListVehicles_SecondPage(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	h.createVehicle(freshPlate(), 10)
	h.createVehicle(freshPlate(), 11)

	page1 := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles?page=1&per_page=1"), nil)
	defer page1.Body.Close()
	require.Equal(t, http.StatusOK, page1.StatusCode)
	_, meta1 := decodePaginatedBody(t, page1)
	require.GreaterOrEqual(t, meta1["total"].(float64), float64(2))

	page2 := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles?page=2&per_page=1"), nil)
	defer page2.Body.Close()
	require.Equal(t, http.StatusOK, page2.StatusCode)
	items2, _ := decodePaginatedBody(t, page2)
	require.Len(t, items2, 1)
}

func TestListVehicles_InvalidStatus_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	resp := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles?status=paused"), nil)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestListVehicles_SearchQuery(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	plate := freshPlate()
	h.createVehicle(plate, 15)

	resp := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles?q="+plate+"&page=1&per_page=10"), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	items, _ := decodePaginatedBody(t, resp)
	require.NotEmpty(t, items)
	assert.Equal(t, plate, items[0].(map[string]any)["license_plate"])

	trimmed := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles?q=%20%20"+plate+"%20%20&page=1&per_page=10"), nil)
	defer trimmed.Body.Close()
	require.Equal(t, http.StatusOK, trimmed.StatusCode)
	trimItems, _ := decodePaginatedBody(t, trimmed)
	require.NotEmpty(t, trimItems)
}

func TestListVehicles_SearchByInternalCode(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	code := "VAN-" + freshPlate()[3:]
	plate := freshPlate()
	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles"), map[string]any{
		"license_plate": plate, "passenger_capacity": 12, "internal_code": code,
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	resp.Body.Close()

	search := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles?q="+code+"&page=1&per_page=10"), nil)
	defer search.Body.Close()
	require.Equal(t, http.StatusOK, search.StatusCode)
	items, _ := decodePaginatedBody(t, search)
	require.NotEmpty(t, items)
	assert.Equal(t, code, items[0].(map[string]any)["internal_code"])
}

func TestGetVehicle_HappyPath(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 20)

	resp := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles/"+id), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	data := decodeData(t, resp)
	assert.Equal(t, id, data["id"])
	assert.Equal(t, float64(20), data["passenger_capacity"])
	assert.Equal(t, false, data["has_active_fixed_costs"])
}

func TestGetVehicle_NotFound_404(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	resp := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles/"+uuid.New().String()), nil)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestGetVehicle_InvalidUUID_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	resp := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles/not-a-uuid"), nil)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestUpdateVehicle_HappyPath(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 10)

	resp := doJSON(t, http.MethodPut, h.URL("/api/v1/vehicles/"+id), map[string]any{
		"license_plate":      freshPlate(),
		"passenger_capacity": 25,
		"internal_code":      "BUS-01",
		"brand":              "Volvo",
		"model":              "B270R",
		"manufacture_year":   2020,
		"vehicle_category":   "onibus",
		"notes":              "fleet update",
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	data := decodeData(t, resp)
	assert.Equal(t, float64(25), data["passenger_capacity"])
	assert.Equal(t, "Volvo", data["brand"])
	assert.Equal(t, "onibus", data["vehicle_category"])
	assert.Equal(t, "BUS-01", data["internal_code"])
}

func TestUpdateVehicle_InvalidPlate_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 10)

	resp := doJSON(t, http.MethodPut, h.URL("/api/v1/vehicles/"+id), map[string]any{
		"license_plate": "!!!", "passenger_capacity": 10,
	})
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestUpdateVehicle_DuplicatePlate_409(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	plate1 := freshPlate()
	plate2 := freshPlate()
	id1 := h.createVehicle(plate1, 10)
	id2 := h.createVehicle(plate2, 10)

	resp := doJSON(t, http.MethodPut, h.URL("/api/v1/vehicles/"+id2), map[string]any{
		"license_plate": plate1, "passenger_capacity": 10,
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusConflict, resp.StatusCode)
	assert.Equal(t, "DUPLICATE_LICENSE_PLATE", decodeErrorCode(t, resp))
	_ = id1
}

// ─── Status patch ────────────────────────────────────────────────────────────

func TestPatchVehicleStatus_Maintenance(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 15)

	pr := doJSON(t, http.MethodPatch, h.URL("/api/v1/vehicles/"+id+"/status"),
		map[string]any{"status": "maintenance", "reason": "revisão", "notes": "oficina central"})
	defer pr.Body.Close()
	require.Equal(t, http.StatusOK, pr.StatusCode)

	vid := uuid.MustParse(id)
	var n int64
	err := sharedPool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM vehicle_status_changes WHERE vehicle_id = $1`, vid).Scan(&n)
	require.NoError(t, err)
	assert.EqualValues(t, 2, n)
}

func TestPatchVehicleStatus_NoOpSameStatus(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 8)
	vid := uuid.MustParse(id)

	pr := doJSON(t, http.MethodPatch, h.URL("/api/v1/vehicles/"+id+"/status"),
		map[string]any{"status": "active"})
	defer pr.Body.Close()
	require.Equal(t, http.StatusOK, pr.StatusCode)

	var n int64
	err := sharedPool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM vehicle_status_changes WHERE vehicle_id = $1`, vid).Scan(&n)
	require.NoError(t, err)
	assert.EqualValues(t, 1, n)
}

func TestInvalidStatusTransition(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 5)

	p1 := doJSON(t, http.MethodPatch, h.URL("/api/v1/vehicles/"+id+"/status"),
		map[string]any{"status": "inactive"})
	p1.Body.Close()
	require.Equal(t, http.StatusOK, p1.StatusCode)

	p2 := doJSON(t, http.MethodPatch, h.URL("/api/v1/vehicles/"+id+"/status"),
		map[string]any{"status": "maintenance"})
	defer p2.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, p2.StatusCode)
}

func TestPatchVehicleStatus_InactiveAndReactivate(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 10)

	inactive := doJSON(t, http.MethodPatch, h.URL("/api/v1/vehicles/"+id+"/status"),
		map[string]any{"status": "inactive", "reason": "venda"})
	inactive.Body.Close()
	require.Equal(t, http.StatusOK, inactive.StatusCode)

	active := doJSON(t, http.MethodPatch, h.URL("/api/v1/vehicles/"+id+"/status"),
		map[string]any{"status": "active", "reason": "retorno frota"})
	active.Body.Close()
	require.Equal(t, http.StatusOK, active.StatusCode)

	hist := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles/"+id+"/status-history?page=1&per_page=20"), nil)
	defer hist.Body.Close()
	require.Equal(t, http.StatusOK, hist.StatusCode)
	items, pag := decodePaginatedBody(t, hist)
	require.GreaterOrEqual(t, pag["total"], float64(3))
	require.NotEmpty(t, items)
}

func TestPatchVehicleStatus_OperationsRole(t *testing.T) {
	h := newHarness(t, "operations")
	vid := seedVehicleRow(t, h.tenant, freshPlate())
	resp := doJSON(t, http.MethodPatch, h.URL("/api/v1/vehicles/"+vid.String()+"/status"),
		map[string]any{"status": "maintenance", "reason": "pneu"})
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestPatchVehicleStatus_ViewerForbidden(t *testing.T) {
	h := newHarness(t, "viewer")
	vid := seedVehicleRow(t, h.tenant, freshPlate())
	resp := doJSON(t, http.MethodPatch, h.URL("/api/v1/vehicles/"+vid.String()+"/status"),
		map[string]any{"status": "maintenance"})
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func TestPatchVehicleStatus_InvalidJSON_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 10)
	req, err := http.NewRequest(http.MethodPatch, h.URL("/api/v1/vehicles/"+id+"/status"), bytes.NewReader([]byte("{")))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestPatchVehicleStatus_RouteManagerForbidden(t *testing.T) {
	h := newHarness(t, "route_manager")
	vid := seedVehicleRow(t, h.tenant, freshPlate())
	resp := doJSON(t, http.MethodPatch, h.URL("/api/v1/vehicles/"+vid.String()+"/status"),
		map[string]any{"status": "maintenance", "reason": "teste"})
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
}

// ─── Fixed costs ─────────────────────────────────────────────────────────────

func TestFixedCostLifecycle(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 12)

	fcBody := map[string]any{
		"category":       "insurance",
		"amount":         "1500.00",
		"periodicity":    "yearly",
		"effective_from": time.Now().UTC().Format("2006-01-02"),
	}
	fr := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles/"+id+"/fixed-costs"), fcBody)
	defer fr.Body.Close()
	require.Equal(t, http.StatusCreated, fr.StatusCode)
	fc := decodeData(t, fr)
	cid := fc["id"].(string)
	assert.Equal(t, h.user.String(), fc["created_by"].(string))

	gv := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles/"+id), nil)
	defer gv.Body.Close()
	require.Equal(t, http.StatusOK, gv.StatusCode)
	assert.Equal(t, true, decodeData(t, gv)["has_active_fixed_costs"])

	del := doJSON(t, http.MethodDelete, h.URL("/api/v1/vehicles/"+id+"/fixed-costs/"+cid), nil)
	defer del.Body.Close()
	require.Equal(t, http.StatusOK, del.StatusCode)

	del2 := doJSON(t, http.MethodDelete, h.URL("/api/v1/vehicles/"+id+"/fixed-costs/"+cid), nil)
	defer del2.Body.Close()
	require.Equal(t, http.StatusConflict, del2.StatusCode)
}

func TestListFixedCosts_HappyPath(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 12)

	create := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles/"+id+"/fixed-costs"), map[string]any{
		"category": "insurance", "amount": "100.00", "periodicity": "monthly",
		"effective_from": time.Now().UTC().Format("2006-01-02"),
	})
	create.Body.Close()
	require.Equal(t, http.StatusCreated, create.StatusCode)

	resp := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles/"+id+"/fixed-costs"), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	arr := decodeDataList(t, resp)
	assert.Len(t, arr, 1)
}

func TestGetFixedCost_HappyPath(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 12)

	cr := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles/"+id+"/fixed-costs"), map[string]any{
		"category": "ipva", "amount": "500.00", "periodicity": "yearly",
		"effective_from": time.Now().UTC().Format("2006-01-02"),
	})
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	cid := decodeData(t, cr)["id"].(string)
	cr.Body.Close()

	resp := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles/"+id+"/fixed-costs/"+cid), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	data := decodeData(t, resp)
	assert.Equal(t, cid, data["id"])
	assert.Equal(t, "ipva", data["category"])
}

func TestUpdateFixedCost_HappyPath(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 12)

	cr := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles/"+id+"/fixed-costs"), map[string]any{
		"category": "insurance", "amount": "100.00", "periodicity": "monthly",
		"effective_from": time.Now().UTC().Format("2006-01-02"),
	})
	cid := decodeData(t, cr)["id"].(string)
	cr.Body.Close()

	resp := doJSON(t, http.MethodPut, h.URL("/api/v1/vehicles/"+id+"/fixed-costs/"+cid), map[string]any{
		"category": "insurance", "amount": "150.00", "periodicity": "monthly",
		"effective_from": time.Now().UTC().Format("2006-01-02"),
		"description":    "updated",
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "150.00", decodeData(t, resp)["amount"])
}

func TestGetFixedCost_NotFound_404(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 10)
	resp := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles/"+id+"/fixed-costs/"+uuid.New().String()), nil)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestGetFixedCost_WrongVehicleID_404(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id1 := h.createVehicle(freshPlate(), 10)
	id2 := h.createVehicle(freshPlate(), 10)

	cr := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles/"+id1+"/fixed-costs"), map[string]any{
		"category": "insurance", "amount": "100.00", "periodicity": "monthly",
		"effective_from": time.Now().UTC().Format("2006-01-02"),
	})
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	cid := decodeData(t, cr)["id"].(string)
	cr.Body.Close()

	resp := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles/"+id2+"/fixed-costs/"+cid), nil)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestCreateFixedCost_ValidationErrors_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 10)
	base := h.URL("/api/v1/vehicles/" + id + "/fixed-costs")

	missing := doJSON(t, http.MethodPost, base, map[string]any{
		"category": "insurance", "amount": "100.00", "periodicity": "monthly",
	})
	missing.Body.Close()
	require.Equal(t, http.StatusBadRequest, missing.StatusCode)

	badDate := doJSON(t, http.MethodPost, base, map[string]any{
		"category": "insurance", "amount": "100.00", "periodicity": "monthly",
		"effective_from": "not-a-date",
	})
	badDate.Body.Close()
	require.Equal(t, http.StatusBadRequest, badDate.StatusCode)

	req, err := http.NewRequest(http.MethodPost, base, bytes.NewReader([]byte("{")))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	invalidJSON, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	invalidJSON.Body.Close()
	require.Equal(t, http.StatusBadRequest, invalidJSON.StatusCode)
}

func TestCreateFixedCost_VehicleNotFound_404(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles/"+uuid.New().String()+"/fixed-costs"), map[string]any{
		"category": "insurance", "amount": "100.00", "periodicity": "monthly",
		"effective_from": time.Now().UTC().Format("2006-01-02"),
	})
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestUpdateFixedCost_InvalidEffectiveFrom_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 12)

	cr := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles/"+id+"/fixed-costs"), map[string]any{
		"category": "insurance", "amount": "100.00", "periodicity": "monthly",
		"effective_from": time.Now().UTC().Format("2006-01-02"),
	})
	cid := decodeData(t, cr)["id"].(string)
	cr.Body.Close()

	resp := doJSON(t, http.MethodPut, h.URL("/api/v1/vehicles/"+id+"/fixed-costs/"+cid), map[string]any{
		"category": "insurance", "amount": "150.00", "periodicity": "monthly",
		"effective_from": "bad-date",
	})
	resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestUpdateFixedCost_InvalidCategory_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 12)

	cr := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles/"+id+"/fixed-costs"), map[string]any{
		"category": "insurance", "amount": "100.00", "periodicity": "monthly",
		"effective_from": time.Now().UTC().Format("2006-01-02"),
	})
	cid := decodeData(t, cr)["id"].(string)
	cr.Body.Close()

	resp := doJSON(t, http.MethodPut, h.URL("/api/v1/vehicles/"+id+"/fixed-costs/"+cid), map[string]any{
		"category": "nope", "amount": "150.00", "periodicity": "monthly",
		"effective_from": time.Now().UTC().Format("2006-01-02"),
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestUpdateFixedCost_TerminatedImmutable_422(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 12)

	cr := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles/"+id+"/fixed-costs"), map[string]any{
		"category": "insurance", "amount": "100.00", "periodicity": "monthly",
		"effective_from": time.Now().UTC().Format("2006-01-02"),
	})
	cid := decodeData(t, cr)["id"].(string)
	cr.Body.Close()

	del := doJSON(t, http.MethodDelete, h.URL("/api/v1/vehicles/"+id+"/fixed-costs/"+cid), nil)
	del.Body.Close()
	require.Equal(t, http.StatusOK, del.StatusCode)

	resp := doJSON(t, http.MethodPut, h.URL("/api/v1/vehicles/"+id+"/fixed-costs/"+cid), map[string]any{
		"category": "insurance", "amount": "150.00", "periodicity": "monthly",
		"effective_from": time.Now().UTC().Format("2006-01-02"),
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	assert.Equal(t, "FIXED_COST_IMMUTABLE", decodeErrorCode(t, resp))
}

func TestUpdateFixedCost_WrongVehicleID_404(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id1 := h.createVehicle(freshPlate(), 12)
	id2 := h.createVehicle(freshPlate(), 12)

	cr := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles/"+id1+"/fixed-costs"), map[string]any{
		"category": "insurance", "amount": "100.00", "periodicity": "monthly",
		"effective_from": time.Now().UTC().Format("2006-01-02"),
	})
	cid := decodeData(t, cr)["id"].(string)
	cr.Body.Close()

	resp := doJSON(t, http.MethodPut, h.URL("/api/v1/vehicles/"+id2+"/fixed-costs/"+cid), map[string]any{
		"category": "insurance", "amount": "150.00", "periodicity": "monthly",
		"effective_from": time.Now().UTC().Format("2006-01-02"),
	})
	resp.Body.Close()
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestListFixedCosts_ActiveOnlyFilter(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 12)

	create := func(cat string) string {
		cr := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles/"+id+"/fixed-costs"), map[string]any{
			"category": cat, "amount": "100.00", "periodicity": "monthly",
			"effective_from": time.Now().UTC().Format("2006-01-02"),
		})
		require.Equal(t, http.StatusCreated, cr.StatusCode)
		cid := decodeData(t, cr)["id"].(string)
		cr.Body.Close()
		return cid
	}

	activeID := create("insurance")
	terminatedID := create("ipva")
	del := doJSON(t, http.MethodDelete, h.URL("/api/v1/vehicles/"+id+"/fixed-costs/"+terminatedID), nil)
	del.Body.Close()
	require.Equal(t, http.StatusOK, del.StatusCode)

	all := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles/"+id+"/fixed-costs"), nil)
	defer all.Body.Close()
	require.Equal(t, http.StatusOK, all.StatusCode)
	assert.Len(t, decodeDataList(t, all), 2)

	active := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles/"+id+"/fixed-costs?active_only=true"), nil)
	defer active.Body.Close()
	require.Equal(t, http.StatusOK, active.StatusCode)
	arr := decodeDataList(t, active)
	require.Len(t, arr, 1)
	assert.Equal(t, activeID, arr[0].(map[string]any)["id"])
}

func TestTerminateFixedCost_NotFound_404(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 12)
	resp := doJSON(t, http.MethodDelete, h.URL("/api/v1/vehicles/"+id+"/fixed-costs/"+uuid.New().String()), nil)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestListFixedCosts_RouteManagerForbidden(t *testing.T) {
	h := newHarness(t, "route_manager")
	vid := seedVehicleRow(t, h.tenant, freshPlate())
	resp := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles/"+vid.String()+"/fixed-costs"), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
}

// ─── Status history / DB trigger ─────────────────────────────────────────────

func TestListStatusHistory_DateRangeFilters(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 10)

	badFrom := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles/"+id+"/status-history?from=not-a-date"), nil)
	badFrom.Body.Close()
	require.Equal(t, http.StatusBadRequest, badFrom.StatusCode)

	badTo := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles/"+id+"/status-history?to=2026/01/01"), nil)
	badTo.Body.Close()
	require.Equal(t, http.StatusBadRequest, badTo.StatusCode)

	future := time.Now().UTC().AddDate(50, 0, 0).Format("2006-01-02")
	respEmpty := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles/"+id+"/status-history?from="+future+"&page=1&per_page=20"), nil)
	defer respEmpty.Body.Close()
	require.Equal(t, http.StatusOK, respEmpty.StatusCode)
	var emptyPage map[string]any
	require.NoError(t, json.NewDecoder(respEmpty.Body).Decode(&emptyPage))
	pagE := emptyPage["pagination"].(map[string]any)
	require.Equal(t, float64(0), pagE["total"])

	past := "2000-01-01"
	respAll := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles/"+id+"/status-history?from="+past+"&to=2099-12-31&page=1&per_page=20"), nil)
	defer respAll.Body.Close()
	require.Equal(t, http.StatusOK, respAll.StatusCode)
	var allPage map[string]any
	require.NoError(t, json.NewDecoder(respAll.Body).Decode(&allPage))
	pagA := allPage["pagination"].(map[string]any)
	require.GreaterOrEqual(t, pagA["total"], float64(1))
}

func TestVehicleStatusChanges_AppendOnlyTriggerRejectsUpdate(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 11)
	vid := uuid.MustParse(id)

	var hid uuid.UUID
	err := sharedPool.QueryRow(context.Background(),
		`SELECT id FROM vehicle_status_changes WHERE vehicle_id = $1 LIMIT 1`, vid).Scan(&hid)
	require.NoError(t, err)

	_, err = sharedPool.Exec(context.Background(),
		`UPDATE vehicle_status_changes SET reason = $1 WHERE id = $2`, "should-fail", hid)
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "append-only") || strings.Contains(err.Error(), "RN-05.12"),
		"expected append-only violation, got: %v", err)
}

// ─── Repository edge cases (infrastructure coverage) ───────────────────────────

func TestRepository_ListClampsPaginationDefaults(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	h.createVehicle(freshPlate(), 10)
	repo := vehicleinfra.NewRepository(sharedPool)

	_, total, err := repo.List(context.Background(), vehicledomain.VehicleFilter{
		TenantID: h.tenant,
		Page:     0,
		Limit:    0,
	})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, total, 1)

	_, totalHigh, err := repo.List(context.Background(), vehicledomain.VehicleFilter{
		TenantID: h.tenant,
		Page:     1,
		Limit:    500,
	})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, totalHigh, 1)
}

func TestRepository_UpdateFixedCost_TerminatedReturnsImmutable(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 12)
	vid := uuid.MustParse(id)
	repo := vehicleinfra.NewRepository(sharedPool)

	cr := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles/"+id+"/fixed-costs"), map[string]any{
		"category": "insurance", "amount": "100.00", "periodicity": "monthly",
		"effective_from": time.Now().UTC().Format("2006-01-02"),
	})
	cid := uuid.MustParse(decodeData(t, cr)["id"].(string))
	cr.Body.Close()

	del := doJSON(t, http.MethodDelete, h.URL("/api/v1/vehicles/"+id+"/fixed-costs/"+cid.String()), nil)
	del.Body.Close()
	require.Equal(t, http.StatusOK, del.StatusCode)

	fc, err := repo.GetFixedCostByID(context.Background(), h.tenant, cid)
	require.NoError(t, err)
	require.NotNil(t, fc.EffectiveUntil)

	err = repo.UpdateFixedCost(context.Background(), &vehicledomain.VehicleFixedCost{
		ID: cid, TenantID: h.tenant, VehicleID: vid,
		Category: vehicledomain.FixedCostInsurance, Amount: "200.00",
		Periodicity: vehicledomain.FixedCostMonthly, EffectiveFrom: time.Now().UTC(),
	})
	require.Error(t, err)
	var imm *vehicledomain.FixedCostImmutableError
	assert.ErrorAs(t, err, &imm)
}

func TestRepository_TerminateFixedCost_NotFound(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	repo := vehicleinfra.NewRepository(sharedPool)

	err := repo.TerminateFixedCost(context.Background(), h.tenant, uuid.New(), time.Now().UTC())
	require.Error(t, err)
	var nfe *vehicledomain.FixedCostNotFoundError
	assert.ErrorAs(t, err, &nfe)
}
