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
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"

	carrierhandler "github.com/FlavioVilaca/tracking/internal/carrier/handler"
	carrierinfra "github.com/FlavioVilaca/tracking/internal/carrier/infrastructure"
	identityinfra "github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
	platformintegrationtest "github.com/FlavioVilaca/tracking/internal/platform/integrationtest"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

var (
	sharedPool      *pgxpool.Pool
	sharedPermCache *identityinfra.InMemoryPermissionCache
	sharedContainer testcontainers.Container
)

func TestMain(m *testing.M) {
	ctx := context.Background()

	pool, container, err := platformintegrationtest.StartPostgresContainer(ctx)
	if err != nil {
		log.Printf("skipping carrier handler integration tests: %v", err)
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
	t      *testing.T
	srv    *httptest.Server
	tenant uuid.UUID
	user   uuid.UUID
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
	tenantID := testfixtures.SeedTenant(t, sharedPool, "carrier-"+role, testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, sharedPool, tenantID)

	repo := carrierinfra.NewRepository(sharedPool)
	h := carrierhandler.New(repo, sharedPermCache)

	r := chi.NewRouter()
	r.Use(makeAuthMiddleware(tenantID, userID, role))
	r.Mount("/api/v1/carriers", h.Routes())

	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)

	return &harness{t: t, srv: srv, tenant: tenantID, user: userID}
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

func sampleCreateBody(cnpj string) map[string]any {
	return map[string]any{
		"name":                  "Trans ABC",
		"legal_name":            "Trans ABC LTDA",
		"document":              cnpj,
		"contact_name":          "Maria",
		"phone":                 "11987654321",
		"email":                 "contato@abc.com",
		"base_address":          "Distrito Industrial, Manaus, AM",
		"base_lat":              -3.118,
		"base_lng":              -60.02,
		"contracted_vehicles":   2,
		"seats_per_vehicle":     44,
		"contract_routes_count": 10,
		"contract_closed_value": 150000,
	}
}

func TestCarrier_CreateGetListUpdatePatch(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	cnpj := testfixtures.FreshCarrierCNPJ()

	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/carriers"), sampleCreateBody(cnpj))
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	created := decodeData(t, resp)
	id, ok := created["id"].(string)
	require.True(t, ok)
	assert.Equal(t, "active", created["status"])
	assert.Equal(t, "150000.00", created["contract_closed_value"])

	resp = doJSON(t, http.MethodGet, h.URL("/api/v1/carriers/"+id), nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	got := decodeData(t, resp)
	assert.Equal(t, id, got["id"])
	assert.Equal(t, cnpj, got["document"])

	resp = doJSON(t, http.MethodGet, h.URL("/api/v1/carriers?q=Trans"), nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var listEnv map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&listEnv))
	items, ok := listEnv["data"].([]any)
	require.True(t, ok)
	assert.NotEmpty(t, items)

	updateBody := sampleCreateBody(cnpj)
	updateBody["name"] = "Trans Updated"
	updateBody["contract_closed_value"] = 200000
	resp = doJSON(t, http.MethodPut, h.URL("/api/v1/carriers/"+id), updateBody)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	updated := decodeData(t, resp)
	assert.Equal(t, "Trans Updated", updated["name"])
	assert.Equal(t, "200000.00", updated["contract_closed_value"])

	resp = doJSON(t, http.MethodPatch, h.URL("/api/v1/carriers/"+id+"/status"), map[string]any{"status": "inactive"})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	inactive := decodeData(t, resp)
	assert.Equal(t, "inactive", inactive["status"])

	resp = doJSON(t, http.MethodPatch, h.URL("/api/v1/carriers/"+id+"/status"), map[string]any{"status": "inactive"})
	require.Equal(t, http.StatusOK, resp.StatusCode)

	resp = doJSON(t, http.MethodPatch, h.URL("/api/v1/carriers/"+id+"/status"), map[string]any{"status": "active"})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	active := decodeData(t, resp)
	assert.Equal(t, "active", active["status"])
}

func TestCarrier_CreateDuplicateDocument_Conflict(t *testing.T) {
	h := newHarness(t, "route_manager")
	cnpj := testfixtures.FreshCarrierCNPJ()

	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/carriers"), sampleCreateBody(cnpj))
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	resp.Body.Close()

	resp = doJSON(t, http.MethodPost, h.URL("/api/v1/carriers"), sampleCreateBody(cnpj))
	assert.Equal(t, http.StatusConflict, resp.StatusCode)
	resp.Body.Close()
}

func TestCarrier_CreateValidationErrors(t *testing.T) {
	h := newHarness(t, "tenant_admin")

	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/carriers"), map[string]any{
		"name": "X", "legal_name": "X", "document": "123", "contact_name": "A",
		"phone": "11987654321", "contracted_vehicles": 1, "seats_per_vehicle": 44,
		"contract_routes_count": 1, "contract_closed_value": 100,
	})
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	resp.Body.Close()
}

func TestCarrier_GetNotFound(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	resp := doJSON(t, http.MethodGet, h.URL("/api/v1/carriers/"+uuid.New().String()), nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp.Body.Close()
}

func TestCarrier_ListInvalidStatusFilter(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	resp := doJSON(t, http.MethodGet, h.URL("/api/v1/carriers?status=blocked"), nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	resp.Body.Close()
}

func TestCarrier_ViewerReadOnly(t *testing.T) {
	h := newHarness(t, "viewer")
	cnpj := testfixtures.FreshCarrierCNPJ()

	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/carriers"), sampleCreateBody(cnpj))
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	resp.Body.Close()

	carrierID := testfixtures.SeedCarrier(t, sharedPool, h.tenant, "Seeded", cnpj)
	resp = doJSON(t, http.MethodGet, h.URL("/api/v1/carriers/"+carrierID.String()), nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	resp.Body.Close()
}

func TestCarrier_InvalidUUID(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	resp := doJSON(t, http.MethodGet, h.URL("/api/v1/carriers/not-a-uuid"), nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	resp.Body.Close()
}

func TestCarrier_DeleteMethodNotAllowed(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	resp := doJSON(t, http.MethodDelete, h.URL("/api/v1/carriers/"+uuid.New().String()), nil)
	assert.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode)
	resp.Body.Close()
}

func TestSeedCarrierHelper(t *testing.T) {
	if sharedPool == nil {
		t.Skip("postgres container not available")
	}
	tenantID := testfixtures.SeedTenant(t, sharedPool, "seed-carrier", testfixtures.FreshTenantCNPJ())
	id := testfixtures.SeedCarrier(t, sharedPool, tenantID, "Helper Carrier", "")
	assert.NotEqual(t, uuid.Nil, id)
}

func TestCarrier_TenantIsolation(t *testing.T) {
	h1 := newHarness(t, "tenant_admin")
	h2 := newHarness(t, "tenant_admin")
	cnpj := testfixtures.FreshCarrierCNPJ()

	resp := doJSON(t, http.MethodPost, h1.URL("/api/v1/carriers"), sampleCreateBody(cnpj))
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	created := decodeData(t, resp)
	id := created["id"].(string)

	resp = doJSON(t, http.MethodGet, h2.URL("/api/v1/carriers/"+id), nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp.Body.Close()
}

func TestCarrier_PatchInvalidStatus(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	cnpj := testfixtures.FreshCarrierCNPJ()
	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/carriers"), sampleCreateBody(cnpj))
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	created := decodeData(t, resp)
	id := created["id"].(string)

	resp = doJSON(t, http.MethodPatch, h.URL(fmt.Sprintf("/api/v1/carriers/%s/status", id)), map[string]any{"status": "blocked"})
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	resp.Body.Close()
}
