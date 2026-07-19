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
	"sync/atomic"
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

func TestMain(m *testing.M) {
	ctx := context.Background()

	pool, container, err := platformintegrationtest.StartPostgresContainer(ctx)
	if err != nil {
		log.Printf("skipping vehicle handler integration tests: %v", err)
		os.Exit(0)
	}
	sharedContainer = container

	if err := platformintegrationtest.ApplyMigrations(ctx, pool, testfixtures.MigrationPathsRelative()); err != nil {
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
	slug := fmt.Sprintf("veh-%s", id.String()[:8])
	_, err := sharedPool.Exec(context.Background(),
		`INSERT INTO tenants (id, name, legal_name, document, email, slug, destination_address, destination_lat, destination_lng, status, timezone, ibge_municipio_id)
		 VALUES ($1, $2, $2, $3, $4, $5, 'Av. Paulista, 1000, São Paulo, SP', -23.5505200, -46.6333080, 'active', 'America/Sao_Paulo', 3550308)`,
		id, name, cnpj, fmt.Sprintf("%s+%s@test.com", name, id), slug,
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
	timelineReader := vehicleinfra.NewTimelineReader(sharedPool)
	h := vehiclehandler.NewWithTimeline(repo, timelineReader, sharedPermCache)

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

func (h *harness) newVehicleBody(plate string, capacity int) map[string]any {
	return map[string]any{
		"carrier_id":         seedCarrier(h.t, h.tenant).String(),
		"license_plate":      plate,
		"passenger_capacity": capacity,
	}
}

func seedCarrier(t *testing.T, tenantID uuid.UUID) uuid.UUID {
	t.Helper()
	return testfixtures.SeedCarrier(t, sharedPool, tenantID, "Vehicle Test Carrier", testfixtures.FreshCarrierCNPJ())
}

func (h *harness) createVehicle(plate string, capacity int) string {
	h.t.Helper()
	carrierID := seedCarrier(h.t, h.tenant)
	body := map[string]any{
		"carrier_id": carrierID.String(), "license_plate": plate, "passenger_capacity": capacity,
	}
	resp := doJSON(h.t, http.MethodPost, h.URL("/api/v1/vehicles"), body)
	defer resp.Body.Close()
	require.Equalf(h.t, http.StatusCreated, resp.StatusCode, "create vehicle %s", plate)
	return decodeData(h.t, resp)["id"].(string)
}

func seedVehicleRow(t *testing.T, tenantID uuid.UUID, licensePlate string) uuid.UUID {
	t.Helper()
	carrierID := testfixtures.SeedCarrier(t, sharedPool, tenantID, "Seed Row Carrier", testfixtures.FreshCarrierCNPJ())
	id := uuid.New()
	_, err := sharedPool.Exec(context.Background(),
		`INSERT INTO vehicles (id, tenant_id, carrier_id, license_plate, passenger_capacity, status)
		 VALUES ($1, $2, $3, $4, 10, 'active')`,
		id, tenantID, carrierID, licensePlate,
	)
	require.NoError(t, err)
	return id
}

// ─── Create / RBAC ───────────────────────────────────────────────────────────

func TestCreateVehicle_HappyPath(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	plate := freshPlate()
	carrierID := seedCarrier(t, h.tenant)

	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles"), map[string]any{
		"carrier_id": carrierID.String(), "license_plate": plate, "passenger_capacity": 42,
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	created := decodeData(t, resp)
	assert.Equal(t, carrierID.String(), created["carrier_id"])
	assert.Equal(t, "active", created["status"])
}

func TestCreateVehicle_WithOptionalFields(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	plate := freshPlate()

	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles"), map[string]any{
		"carrier_id": seedCarrier(t, h.tenant).String(),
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
	body := h.newVehicleBody(plate, 10)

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
	bodyA := a.newVehicleBody(plate, 20)
	bodyB := b.newVehicleBody(plate, 20)

	resp1 := doJSON(t, http.MethodPost, a.URL("/api/v1/vehicles"), bodyA)
	resp1.Body.Close()
	require.Equal(t, http.StatusCreated, resp1.StatusCode)

	resp2 := doJSON(t, http.MethodPost, b.URL("/api/v1/vehicles"), bodyB)
	defer resp2.Body.Close()
	require.Equal(t, http.StatusCreated, resp2.StatusCode)
}

func TestCreateVehicle_RouteManagerForbidden(t *testing.T) {
	h := newHarness(t, "route_manager")
	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles"), h.newVehicleBody(freshPlate(), 10))
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func TestCreateVehicle_OperationsAllowed(t *testing.T) {
	h := newHarness(t, "operations")
	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles"), h.newVehicleBody(freshPlate(), 10))
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
}

func TestCreateVehicle_ViewerRBAC_Forbidden(t *testing.T) {
	h := newHarness(t, "viewer")
	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles"), h.newVehicleBody(freshPlate(), 10))
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
	assert.Equal(t, "FORBIDDEN", decodeErrorCode(t, resp))
}

func TestCreateVehicle_RouteManagerRBAC_Forbidden(t *testing.T) {
	h := newHarness(t, "route_manager")
	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles"), h.newVehicleBody(freshPlate(), 10))
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
	assert.Equal(t, "FORBIDDEN", decodeErrorCode(t, resp))
}

func TestInvalidPlate(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles"), map[string]any{
		"carrier_id": seedCarrier(t, h.tenant).String(), "license_plate": "INVALID", "passenger_capacity": 10,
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
		"carrier_id": seedCarrier(t, h.tenant).String(),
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
	assert.NotEmpty(t, data["carrier_id"])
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
		"carrier_id":         seedCarrier(t, h.tenant).String(),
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
		"carrier_id": seedCarrier(t, h.tenant).String(), "license_plate": "!!!", "passenger_capacity": 10,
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
		"carrier_id": seedCarrier(t, h.tenant).String(), "license_plate": plate1, "passenger_capacity": 10,
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusConflict, resp.StatusCode)
	assert.Equal(t, "DUPLICATE_LICENSE_PLATE", decodeErrorCode(t, resp))
	_ = id1
}


// ─── Create validation / carrier ─────────────────────────────────────────────

func TestUpdateVehicle_MissingCarrier_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 10)
	resp := doJSON(t, http.MethodPut, h.URL("/api/v1/vehicles/"+id), map[string]any{
		"license_plate": freshPlate(), "passenger_capacity": 10,
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestCreateVehicle_InactiveCarrierWarning(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	carrierID := seedCarrier(t, h.tenant)
	_, err := sharedPool.Exec(context.Background(), `UPDATE carriers SET status = 'inactive' WHERE id = $1`, carrierID)
	require.NoError(t, err)

	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles"), map[string]any{
		"carrier_id": carrierID.String(), "license_plate": freshPlate(), "passenger_capacity": 10,
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	data := decodeData(t, resp)
	warnings, ok := data["warnings"].([]any)
	require.True(t, ok)
	assert.Contains(t, warnings, "carrier_inactive")
}

func TestCreateVehicle_MissingCarrier_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles"), map[string]any{
		"license_plate": freshPlate(), "passenger_capacity": 10,
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestCreateVehicle_UnknownCarrier_404(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/vehicles"), map[string]any{
		"carrier_id": uuid.New().String(), "license_plate": freshPlate(), "passenger_capacity": 10,
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
}

// ─── Status patch ────────────────────────────────────────────────────────────

func TestPatchVehicleStatus_Inactive(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 15)

	pr := doJSON(t, http.MethodPatch, h.URL("/api/v1/vehicles/"+id+"/status"),
		map[string]any{"status": "inactive"})
	defer pr.Body.Close()
	require.Equal(t, http.StatusOK, pr.StatusCode)

	data := decodeData(t, pr)
	vehicle := data["vehicle"].(map[string]any)
	assert.Equal(t, "inactive", vehicle["status"])
}

func TestPatchVehicleStatus_NoOpSameStatus(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 8)

	pr := doJSON(t, http.MethodPatch, h.URL("/api/v1/vehicles/"+id+"/status"),
		map[string]any{"status": "active"})
	defer pr.Body.Close()
	require.Equal(t, http.StatusOK, pr.StatusCode)
}

func TestPatchVehicleStatus_InvalidStatus_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 5)

	resp := doJSON(t, http.MethodPatch, h.URL("/api/v1/vehicles/"+id+"/status"),
		map[string]any{"status": "maintenance"})
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestPatchVehicleStatus_InactiveAndReactivate(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 10)

	inactive := doJSON(t, http.MethodPatch, h.URL("/api/v1/vehicles/"+id+"/status"),
		map[string]any{"status": "inactive"})
	inactive.Body.Close()
	require.Equal(t, http.StatusOK, inactive.StatusCode)

	active := doJSON(t, http.MethodPatch, h.URL("/api/v1/vehicles/"+id+"/status"),
		map[string]any{"status": "active"})
	active.Body.Close()
	require.Equal(t, http.StatusOK, active.StatusCode)

	get := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles/"+id), nil)
	defer get.Body.Close()
	require.Equal(t, http.StatusOK, get.StatusCode)
	assert.Equal(t, "active", decodeData(t, get)["status"])
}

func TestPatchVehicleStatus_OperationsRole(t *testing.T) {
	h := newHarness(t, "operations")
	vid := seedVehicleRow(t, h.tenant, freshPlate())
	resp := doJSON(t, http.MethodPatch, h.URL("/api/v1/vehicles/"+vid.String()+"/status"),
		map[string]any{"status": "inactive"})
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestPatchVehicleStatus_ViewerForbidden(t *testing.T) {
	h := newHarness(t, "viewer")
	vid := seedVehicleRow(t, h.tenant, freshPlate())
	resp := doJSON(t, http.MethodPatch, h.URL("/api/v1/vehicles/"+vid.String()+"/status"),
		map[string]any{"status": "inactive"})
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
		map[string]any{"status": "inactive"})
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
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

func TestRepository_GetCarrierInTenant(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	carrierID := seedCarrier(t, h.tenant)
	repo := vehicleinfra.NewRepository(sharedPool)

	status, err := repo.GetCarrierInTenant(context.Background(), h.tenant, carrierID)
	require.NoError(t, err)
	assert.Equal(t, "active", status)

	_, err = repo.GetCarrierInTenant(context.Background(), h.tenant, uuid.New())
	require.Error(t, err)
	var cnf *vehicledomain.CarrierNotFoundError
	assert.ErrorAs(t, err, &cnf)
}

func TestGetVehicleTimeline_NotFoundVehicle(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	resp := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles/"+uuid.New().String()+"/timeline?page=1&per_page=10"), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestGetVehicleTimeline_InvalidFrom_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 10)
	resp := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles/"+id+"/timeline?from=bad-date"), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestGetVehicleTimeline_HappyPath(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := h.createVehicle(freshPlate(), 10)
	resp := doJSON(t, http.MethodGet, h.URL("/api/v1/vehicles/"+id+"/timeline?page=1&per_page=10&from=2000-01-01&to=2099-01-01"), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var body map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Contains(t, body, "summary")
	assert.Contains(t, body, "pagination")
}

func TestCreateVehicle_InvalidJSON_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	req, err := http.NewRequest(http.MethodPost, h.URL("/api/v1/vehicles"), bytes.NewReader([]byte("{")))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestRepository_UpdateStatus(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	id := uuid.MustParse(h.createVehicle(freshPlate(), 10))
	repo := vehicleinfra.NewRepository(sharedPool)

	require.NoError(t, repo.UpdateStatus(context.Background(), h.tenant, id, vehicledomain.VehicleStatusInactive))
	v, err := repo.GetByID(context.Background(), h.tenant, id)
	require.NoError(t, err)
	assert.Equal(t, vehicledomain.VehicleStatusInactive, v.Status)
}
