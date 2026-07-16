//go:build integration
// +build integration

// Integration tests for module 03 v3.0:
//   - Client CRUD: slug is server-generated on POST (not accepted in JSON body), phone, CNPJ uniqueness per tenant.
//   - N revenue contracts per client (immutable header + addendums as versions).
//   - Route coverage 1:1 with an active contract (partial unique index).
//   - Cross-module RouteOperationalStatusPort is asserted via an in-memory spy
//     because module 08 is not the subject under test.
//
// Conventions:
//   - One shared Postgres container for the whole package (TestMain), with all
//     migrations applied up-front. Each test seeds its own tenant + user, so
//     isolation is structural (no TRUNCATE between tests).
//   - All HTTP mutations go through the real ClientHandler (three sub-routers)
//     guarded by the real permission cache.
//   - Assertions target stable error codes (DUPLICATE_CLIENT_DOCUMENT,
//     DUPLICATE_CONTRACT_CODE, MODALITY_NOT_SUPPORTED, ROUTE_ALREADY_COVERED,
//     CONTRACT_ALREADY_TERMINATED, ROUTE_NOT_COVERED_BY_CONTRACT, etc.).

package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/FlavioVilaca/tracking/internal/client/domain"
	clienthandler "github.com/FlavioVilaca/tracking/internal/client/handler"
	clientinfra "github.com/FlavioVilaca/tracking/internal/client/infrastructure"
	identityinfra "github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/platform/database"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

// ─── Shared container (TestMain) ─────────────────────────────────────────────

var (
	sharedPool      *pgxpool.Pool
	sharedPermCache *identityinfra.InMemoryPermissionCache
	sharedContainer testcontainers.Container
	// counters used to generate unique test fixtures (license plate, route code)
	plateCounter int32
	routeCounter int32
	// mu protects access to package-level test fixtures that could be
	// written concurrently in -parallel runs (we don't use t.Parallel()
	// yet, but keep the guards to future-proof the suite).
	seedMu sync.Mutex
)

func TestMain(m *testing.M) {
	ctx := context.Background()

	pgContainer, err := postgres.Run(ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("tracking_test"),
		postgres.WithUsername("tracking"),
		postgres.WithPassword("tracking"),
	)
	if err != nil {
		log.Printf("skipping: could not start postgres container: %v", err)
		os.Exit(0)
	}
	sharedContainer = pgContainer

	connStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = pgContainer.Terminate(ctx)
		log.Fatalf("connection string: %v", err)
	}
	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		_ = pgContainer.Terminate(ctx)
		log.Fatalf("pool: %v", err)
	}

	// Windows Docker Desktop: ping retry until ready.
	var pingErr error
	for i := 0; i < 30; i++ {
		if pingErr = pool.Ping(ctx); pingErr == nil {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if pingErr != nil {
		pool.Close()
		_ = pgContainer.Terminate(ctx)
		log.Fatalf("ping: %v", pingErr)
	}

	if err := applyMigrations(ctx, pool); err != nil {
		pool.Close()
		_ = pgContainer.Terminate(ctx)
		log.Fatalf("migrations: %v", err)
	}

	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	if err := permCache.Load(ctx); err != nil {
		pool.Close()
		_ = pgContainer.Terminate(ctx)
		log.Fatalf("permission cache load: %v", err)
	}

	sharedPool = pool
	sharedPermCache = permCache

	code := m.Run()

	pool.Close()
	_ = pgContainer.Terminate(ctx)
	os.Exit(code)
}

// migrationsOrder lists the subset of migrations required by module 03 tests.
// IBGE migrations (0013–0015) are skipped: they only rewrite tenants to use
// ibge_municipio_id, which is irrelevant for the module 03 boundary tests.
var migrationsOrder = []string{
	"../../../db/migrations/0001_create_tenants.up.sql",
	"../../../db/migrations/0002_create_auth_tables.up.sql",
	"../../../db/migrations/0003_create_credentials_tables.up.sql",
	"../../../db/migrations/0004_create_device_token_tables.up.sql",
	"../../../db/migrations/0005_create_clients_tables.up.sql",
	"../../../db/migrations/0006_create_vehicles_tables.up.sql",
	"../../../db/migrations/0007_create_drivers_tables.up.sql",
	"../../../db/migrations/0008_create_routes_tables.up.sql",
	"../../../db/migrations/0010_seed_tenant_permissions.up.sql",
	"../../../db/migrations/0011_seed_revenue_contract_permissions.up.sql",
	"../../../db/migrations/0016_seed_client_permissions.up.sql",
	"../../../db/migrations/0017_clients_phone.up.sql",
	"../../../db/migrations/0019_create_revenue_contract_versions_coverage.up.sql",
	"../../../db/migrations/0038_motor_contract_vehicle.up.sql",
}

func applyMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	for _, f := range migrationsOrder {
		b, err := os.ReadFile(f)
		if err != nil {
			return fmt.Errorf("read %s: %w", f, err)
		}
		if _, err := pool.Exec(ctx, string(b)); err != nil {
			return fmt.Errorf("apply %s: %w", f, err)
		}
	}
	return nil
}

// ─── Fixtures ────────────────────────────────────────────────────────────────

// Valid CNPJs (14 digits, check digits correct). Shared across tests; uniqueness
// is per tenant at the client level, so the same CNPJ may appear in different
// tenants without collision.
const (
	validClientCNPJ  = "11222333000181"
	validClientCNPJ2 = "11444777000161"
	tenantCNPJ1      = "07526557000100"
	tenantCNPJ2      = "27865757000102"
	tenantCNPJ3      = "47960950000121"
)

type spyOpCall struct {
	TenantID uuid.UUID
	RouteID  uuid.UUID
	Status   domain.RouteOperationalStatus
}

// spyOpStatusPort is a RouteOperationalStatusPort that records every call.
// Module 03's use cases invoke it right after the transaction commits, so by
// the time the HTTP response is returned, Calls() already contains the entry.
type spyOpStatusPort struct {
	mu    sync.Mutex
	calls []spyOpCall
	fail  error
}

func (p *spyOpStatusPort) SetOperationalStatus(_ context.Context, tenantID, routeID uuid.UUID, status domain.RouteOperationalStatus) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, spyOpCall{tenantID, routeID, status})
	return p.fail
}

func (p *spyOpStatusPort) Calls() []spyOpCall {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]spyOpCall, len(p.calls))
	copy(out, p.calls)
	return out
}

// harness wraps a single-test HTTP server with pre-seeded tenant/user and a
// handler wired to the real Postgres repos plus the spy port.
type harness struct {
	t       *testing.T
	srv     *httptest.Server
	spy     *spyOpStatusPort
	tenant  uuid.UUID
	user    uuid.UUID
	handler *clienthandler.ClientHandler
}

func newHarness(t *testing.T, role string) *harness {
	t.Helper()
	if sharedPool == nil {
		t.Skip("postgres container not available (TestMain skipped)")
	}
	tenantID := seedTenant(t, "tenant-"+role, freshTenantCNPJ())
	userID := seedUser(t, tenantID)

	return newHarnessForTenant(t, tenantID, userID, role)
}

func newHarnessForTenant(t *testing.T, tenantID, userID uuid.UUID, role string) *harness {
	t.Helper()
	spy := &spyOpStatusPort{}

	clientRepo := clientinfra.NewClientRepository(sharedPool)
	contractRepo := clientinfra.NewRevenueContractRepository(sharedPool)
	versionRepo := clientinfra.NewRevenueContractVersionRepository(sharedPool)
	coverageRepo := clientinfra.NewRouteCoverageRepository(sharedPool)
	codeSequencer := clientinfra.NewRevenueContractCodeSequencer(sharedPool)
	txManager := database.NewPgxTxManager(sharedPool)

	h := clienthandler.New(
		clientRepo, contractRepo, versionRepo, coverageRepo,
		spy, codeSequencer, txManager, sharedPermCache,
	)

	r := chi.NewRouter()
	r.Group(func(r chi.Router) {
		r.Use(makeAuthMiddleware(tenantID, userID, role))
		r.Mount("/api/v1/clients", h.Routes())
		r.Mount("/api/v1/revenue-contracts", h.RevenueContractRoutes())
		r.Mount("/api/v1/routes", h.RouteHelperRoutes())
	})

	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)

	return &harness{
		t:       t,
		srv:     srv,
		spy:     spy,
		tenant:  tenantID,
		user:    userID,
		handler: h,
	}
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

func makeAuthMiddlewareNoTenant(userID uuid.UUID, role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := middleware.WithUserID(r.Context(), userID)
			ctx = middleware.WithUserRole(ctx, role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// URL returns a URL inside the test server.
func (h *harness) URL(path string) string { return h.srv.URL + path }

// ─── Seed helpers ────────────────────────────────────────────────────────────

var tenantCNPJCounter int64

// freshTenantCNPJ returns a 14-digit numeric string unique for this process.
// Tenants.document only requires UNIQUE + 14 chars (no check-digit validation).
func freshTenantCNPJ() string {
	n := atomic.AddInt64(&tenantCNPJCounter, 1)
	return fmt.Sprintf("99%012d", n)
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

// seedRoute creates a fully-FK'd route row (vehicle + driver + user) and
// returns the route UUID. Client must already exist.
func seedRoute(t *testing.T, tenantID, clientID uuid.UUID, slug string) uuid.UUID {
	t.Helper()
	seedMu.Lock()
	defer seedMu.Unlock()

	ctx := context.Background()

	// driver user (distinct from the caller user)
	driverUserID := uuid.New()
	_, err := sharedPool.Exec(ctx,
		`INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,$3,$4,'active')`,
		driverUserID, tenantID, "Driver User", fmt.Sprintf("drv-%s@test.com", driverUserID))
	require.NoError(t, err)

	vehicleID := uuid.New()
	plate := fmt.Sprintf("ABC%04d", atomic.AddInt32(&plateCounter, 1))
	_, err = sharedPool.Exec(ctx,
		`INSERT INTO vehicles (id, tenant_id, license_plate, passenger_capacity)
		 VALUES ($1,$2,$3,30)`,
		vehicleID, tenantID, plate)
	require.NoError(t, err)

	driverID := uuid.New()
	_, err = sharedPool.Exec(ctx,
		`INSERT INTO drivers (id, tenant_id, user_id, name) VALUES ($1,$2,$3,'Driver Test')`,
		driverID, tenantID, driverUserID)
	require.NoError(t, err)

	seq := atomic.AddInt32(&routeCounter, 1)
	routeID := uuid.New()
	_, err = sharedPool.Exec(ctx,
		`INSERT INTO routes (id, tenant_id, client_id, vehicle_id, driver_id,
		                     internal_code, code, name, arrival_deadline)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'07:30')`,
		routeID, tenantID, clientID, vehicleID, driverID,
		fmt.Sprintf("R-%s-%04d", slug, seq),
		fmt.Sprintf("RT-%04d", seq),
		"Rota Teste")
	require.NoError(t, err)
	return routeID
}

// ─── HTTP helpers ────────────────────────────────────────────────────────────

func doPost(t *testing.T, url string, body any) *http.Response {
	t.Helper()
	b, err := json.Marshal(body)
	require.NoError(t, err)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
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

func doDelete(t *testing.T, url string, body any) *http.Response {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		require.NoError(t, err)
		reader = bytes.NewReader(b)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(http.MethodDelete, url, reader)
	require.NoError(t, err)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func doGet(t *testing.T, url string) *http.Response {
	t.Helper()
	resp, err := http.Get(url) //nolint:noctx
	require.NoError(t, err)
	return resp
}

func decodeData(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()
	var env map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
	d, ok := env["data"]
	require.True(t, ok, "response missing 'data' envelope: %v", env)
	m, ok := d.(map[string]any)
	require.True(t, ok, "'data' is not an object: %T", d)
	return m
}

func decodeDataList(t *testing.T, resp *http.Response) []any {
	t.Helper()
	var env map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
	d, ok := env["data"]
	require.True(t, ok, "response missing 'data' envelope: %v", env)
	arr, ok := d.([]any)
	require.True(t, ok, "'data' is not a list: %T", d)
	return arr
}

func decodePaginatedBody(t *testing.T, resp *http.Response) (items []any, pagination map[string]any) {
	t.Helper()
	var result map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
	items, ok := result["data"].([]any)
	require.True(t, ok, "'data' is not a list: %T", result["data"])
	pagination, ok = result["pagination"].(map[string]any)
	require.True(t, ok, "response missing 'pagination': %v", result)
	return items, pagination
}

func decodeErrorCode(t *testing.T, resp *http.Response) string {
	t.Helper()
	var env map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
	errObj, ok := env["error"].(map[string]any)
	require.True(t, ok, "response missing 'error' envelope: %v", env)
	code, _ := errObj["code"].(string)
	return code
}

// ─── Request factories ───────────────────────────────────────────────────────

func validClientBody(slug, document string) map[string]any {
	return map[string]any{
		"name":                 "Fábrica " + slug,
		"legal_name":           "Fábrica " + slug + " LTDA",
		"document":             document,
		"address_street":       "Rua Industrial",
		"address_number":       "100",
		"address_neighborhood": "Distrito Industrial",
		"address_city":         "São Paulo",
		"address_state":        "SP",
		"address_zip":          "01310100",
		"lat":                  -23.5505,
		"lng":                  -46.6333,
		"phone":                "11972346639",
	}
}

// createClient posts a valid client via the harness's tenant_admin route.
// Returns the created client id (UUID string).
func (h *harness) createClient(slug, document string) string {
	h.t.Helper()
	resp := doPost(h.t, h.URL("/api/v1/clients"), validClientBody(slug, document))
	defer resp.Body.Close()
	require.Equalf(h.t, http.StatusCreated, resp.StatusCode, "create client %q failed", slug)
	data := decodeData(h.t, resp)
	return data["id"].(string)
}

// closedContractMotorFields are required since migration 0038 (M08 motor contract).
func closedContractMotorFields() map[string]any {
	return map[string]any{
		"contracted_route_count":     10,
		"allowed_vehicle_categories": []string{"onibus"},
	}
}

// createContract posts a valid revenue contract for the given client.
// modality must be "closed_contract" in the pilot. value is global_value.
func (h *harness) createContract(clientID, code, modality string, value float64, effectiveFrom string, routeIDs ...uuid.UUID) map[string]any {
	h.t.Helper()
	body := map[string]any{
		"code":           code,
		"modality":       modality,
		"effective_from": effectiveFrom,
	}
	for k, v := range closedContractMotorFields() {
		body[k] = v
	}
	body["global_value"] = value
	if len(routeIDs) > 0 {
		ids := make([]string, len(routeIDs))
		for i, id := range routeIDs {
			ids[i] = id.String()
		}
		body["route_ids"] = ids
	}
	resp := doPost(h.t, h.URL("/api/v1/clients/"+clientID+"/revenue-contracts"), body)
	defer resp.Body.Close()
	require.Equalf(h.t, http.StatusCreated, resp.StatusCode, "create contract %q failed", code)
	return decodeData(h.t, resp)
}

// ─── Client tests ────────────────────────────────────────────────────────────

func TestCreateClient_HappyPath(t *testing.T) {
	h := newHarness(t, "tenant_admin")

	resp := doPost(t, h.URL("/api/v1/clients"), validClientBody("fabrica-sp", validClientCNPJ))
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	data := decodeData(t, resp)
	assert.Equal(t, "fabrica-fabrica-sp", data["slug"])
	assert.Equal(t, "active", data["status"])
	assert.Equal(t, float64(0), data["active_contracts_count"])
	assert.Equal(t, false, data["has_active_contract"])
}

func TestCreateClient_SameNameDifferentCNPJ_SecondSlugGetsSuffix_201(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	h.createClient("factory-a", validClientCNPJ)

	body := validClientBody("factory-a", validClientCNPJ2) // same display name → base slug collides; server appends -2
	resp := doPost(t, h.URL("/api/v1/clients"), body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	data := decodeData(t, resp)
	assert.Equal(t, "fabrica-factory-a-2", data["slug"])
}

func TestCreateClient_DuplicateDocumentSameTenant_409(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	h.createClient("factory-a", validClientCNPJ)

	body := validClientBody("factory-b", validClientCNPJ) // same CNPJ, different slug
	resp := doPost(t, h.URL("/api/v1/clients"), body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusConflict, resp.StatusCode)
	assert.Equal(t, "DUPLICATE_CLIENT_DOCUMENT", decodeErrorCode(t, resp))
}

func TestCreateClient_DuplicateDocumentDifferentTenants_Allowed(t *testing.T) {
	// tenant 1
	h1 := newHarness(t, "tenant_admin")
	h1.createClient("factory-a", validClientCNPJ)

	// tenant 2 re-uses the same CNPJ — allowed.
	h2 := newHarness(t, "tenant_admin")
	h2.createClient("factory-a", validClientCNPJ)
}

// C4 / M03 RBAC: roles without client.manage must receive 403 before domain validation.
func TestCreateClient_FinanceRBAC_Forbidden(t *testing.T) {
	h := newHarness(t, "finance")

	resp := doPost(t, h.URL("/api/v1/clients"), validClientBody("fab-smoke-rbac", validClientCNPJ))
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
	assert.Equal(t, "FORBIDDEN", decodeErrorCode(t, resp))
}

func TestCreateClient_RouteManagerRBAC_Forbidden(t *testing.T) {
	h := newHarness(t, "route_manager")

	resp := doPost(t, h.URL("/api/v1/clients"), validClientBody("fab-smoke-rbac", validClientCNPJ2))
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
	assert.Equal(t, "FORBIDDEN", decodeErrorCode(t, resp))
}

func TestCreateClient_MissingTenantContext_403(t *testing.T) {
	// Manually build the router without WithTenantID.
	tenantID := seedTenant(t, "no-tenant", freshTenantCNPJ())
	userID := seedUser(t, tenantID)

	clientRepo := clientinfra.NewClientRepository(sharedPool)
	contractRepo := clientinfra.NewRevenueContractRepository(sharedPool)
	versionRepo := clientinfra.NewRevenueContractVersionRepository(sharedPool)
	coverageRepo := clientinfra.NewRouteCoverageRepository(sharedPool)
	codeSequencer := clientinfra.NewRevenueContractCodeSequencer(sharedPool)
	txManager := database.NewPgxTxManager(sharedPool)
	spy := &spyOpStatusPort{}

	h := clienthandler.New(
		clientRepo, contractRepo, versionRepo, coverageRepo,
		spy, codeSequencer, txManager, sharedPermCache,
	)

	r := chi.NewRouter()
	r.Use(makeAuthMiddlewareNoTenant(userID, "tenant_admin"))
	r.Mount("/api/v1/clients", h.Routes())
	srv := httptest.NewServer(r)
	defer srv.Close()

	resp := doPost(t, srv.URL+"/api/v1/clients", validClientBody("factory-a", validClientCNPJ))
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func TestPlatformAdmin_TenantBusinessAPIsForbidden(t *testing.T) {
	// Simulate a platform token (no tenant in context) hitting a tenant business API.
	// This must be rejected even if RBAC permissions drift (defense in depth).
	userID := uuid.New()
	_, err := sharedPool.Exec(context.Background(),
		`INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1, NULL, $2, $3, 'active')`,
		userID, "Platform User", fmt.Sprintf("platform-%s@test.com", userID),
	)
	require.NoError(t, err)

	clientRepo := clientinfra.NewClientRepository(sharedPool)
	contractRepo := clientinfra.NewRevenueContractRepository(sharedPool)
	versionRepo := clientinfra.NewRevenueContractVersionRepository(sharedPool)
	coverageRepo := clientinfra.NewRouteCoverageRepository(sharedPool)
	codeSequencer := clientinfra.NewRevenueContractCodeSequencer(sharedPool)
	txManager := database.NewPgxTxManager(sharedPool)
	spy := &spyOpStatusPort{}

	h := clienthandler.New(
		clientRepo, contractRepo, versionRepo, coverageRepo,
		spy, codeSequencer, txManager, sharedPermCache,
	)

	r := chi.NewRouter()
	r.Group(func(r chi.Router) {
		r.Use(makeAuthMiddlewareNoTenant(userID, "platform_admin"))
		r.Use(middleware.RequireTenantScope)
		r.Mount("/api/v1/clients", h.Routes())
	})
	srv := httptest.NewServer(r)
	defer srv.Close()

	resp := doGet(t, srv.URL+"/api/v1/clients?page=1&per_page=10")
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func TestCreateClient_UnknownTenantUUID_400(t *testing.T) {
	// Real user but a fake tenant_id in the context.
	realTenant := seedTenant(t, "real-t", freshTenantCNPJ())
	userID := seedUser(t, realTenant)
	fakeTenant := uuid.New()

	h := newHarnessForTenant(t, fakeTenant, userID, "tenant_admin")
	resp := doPost(t, h.URL("/api/v1/clients"), validClientBody("factory-a", validClientCNPJ))
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.Equal(t, "VALIDATION_FAILED", decodeErrorCode(t, resp))
}

func TestCreateClient_InvalidLat_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	body := validClientBody("factory-a", validClientCNPJ)
	body["lat"] = 95.0
	resp := doPost(t, h.URL("/api/v1/clients"), body)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestCreateClient_ServerGeneratesSlug_201(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	body := validClientBody("placeholder", validClientCNPJ)
	resp := doPost(t, h.URL("/api/v1/clients"), body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var env map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
	data := env["data"].(map[string]any)
	assert.Equal(t, "fabrica-placeholder", data["slug"]) // "Fábrica placeholder"
}

func TestUpdateClient_SlugImmutable_AndInactiveLock(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)

	// Deactivate
	patch := doPatch(t, h.URL("/api/v1/clients/"+clientID+"/status"),
		map[string]any{"status": "inactive"})
	patch.Body.Close()
	require.Equal(t, http.StatusOK, patch.StatusCode)

	// Update on inactive → 422 CLIENT_INACTIVE_CADASTRO_LOCKED.
	put := validClientBody("factory-a", validClientCNPJ) // identity fields in body are ignored on PUT
	put["address_street"] = "Rua Nova"
	resp := doPut(t, h.URL("/api/v1/clients/"+clientID), put)
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	assert.Equal(t, "CLIENT_INACTIVE_CADASTRO_LOCKED", decodeErrorCode(t, resp))

	// Reactivate then update → 200; slug did not change.
	re := doPatch(t, h.URL("/api/v1/clients/"+clientID+"/status"),
		map[string]any{"status": "active"})
	re.Body.Close()
	require.Equal(t, http.StatusOK, re.StatusCode)

	resp2 := doPut(t, h.URL("/api/v1/clients/"+clientID), put)
	defer resp2.Body.Close()
	require.Equal(t, http.StatusOK, resp2.StatusCode)
	data := decodeData(t, resp2)
	assert.Equal(t, "fabrica-factory-a", data["slug"], "slug must remain immutable")
	assert.Equal(t, "Rua Nova", data["address_street"])
}

func TestClientDelete_MethodNotAllowed_405(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)

	resp := doDelete(t, h.URL("/api/v1/clients/"+clientID), nil)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode)
	assert.Equal(t, "METHOD_NOT_ALLOWED", decodeErrorCode(t, resp))
}

func TestListClients_ReturnsPaginatedResults(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	h.createClient("factory-a", validClientCNPJ)
	h.createClient("factory-b", validClientCNPJ2)

	resp := doGet(t, h.URL("/api/v1/clients?page=1&per_page=10"))
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	items, meta := decodePaginatedBody(t, resp)
	assert.GreaterOrEqual(t, len(items), 2)
	assert.Equal(t, float64(1), meta["page"])
	assert.GreaterOrEqual(t, meta["total"].(float64), float64(2))

	first := items[0].(map[string]any)
	assert.NotEmpty(t, first["slug"])
	assert.NotEmpty(t, first["document"])
}

func TestListClients_PicklistMode(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)

	resp := doGet(t, h.URL("/api/v1/clients?picklist=true&page=1&per_page=10"))
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	items, meta := decodePaginatedBody(t, resp)
	require.NotEmpty(t, items)
	assert.GreaterOrEqual(t, meta["total"].(float64), float64(1))

	found := false
	for _, raw := range items {
		item := raw.(map[string]any)
		if item["id"].(string) == clientID {
			found = true
			assert.NotEmpty(t, item["name"])
			assert.Equal(t, "active", item["status"])
			_, hasSlug := item["slug"]
			assert.False(t, hasSlug, "picklist must not expose full client fields")
		}
	}
	assert.True(t, found, "created client must appear in picklist")
}

func TestListClients_InvalidStatusFilter_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")

	resp := doGet(t, h.URL("/api/v1/clients?status=invalid"))
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestListClients_StatusFilterActive_ExcludesInactive(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	activeID := h.createClient("factory-a", validClientCNPJ)
	inactiveID := h.createClient("factory-b", validClientCNPJ2)

	patch := doPatch(t, h.URL("/api/v1/clients/"+inactiveID+"/status"),
		map[string]any{"status": "inactive"})
	patch.Body.Close()
	require.Equal(t, http.StatusOK, patch.StatusCode)

	resp := doGet(t, h.URL("/api/v1/clients?status=active&page=1&per_page=50"))
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	items, _ := decodePaginatedBody(t, resp)
	ids := make([]string, 0, len(items))
	for _, raw := range items {
		ids = append(ids, raw.(map[string]any)["id"].(string))
	}
	assert.Contains(t, ids, activeID)
	assert.NotContains(t, ids, inactiveID)
}

func TestGetClient_HappyPath_WithActiveContracts(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)
	contract := h.createContract(clientID, "C-0001", "closed_contract", 10.0, "2026-01-01")

	resp := doGet(t, h.URL("/api/v1/clients/"+clientID))
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	data := decodeData(t, resp)
	assert.Equal(t, clientID, data["id"])
	assert.Equal(t, "fabrica-factory-a", data["slug"])
	assert.Equal(t, float64(1), data["active_contracts_count"])

	activeContracts, ok := data["active_contracts"].([]any)
	require.True(t, ok, "tenant_admin must see active_contracts on GET client")
	require.Len(t, activeContracts, 1)
	assert.Equal(t, contract["id"], activeContracts[0].(map[string]any)["id"])
}

func TestGetClient_NotFound_404(t *testing.T) {
	h := newHarness(t, "tenant_admin")

	resp := doGet(t, h.URL("/api/v1/clients/"+uuid.New().String()))
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestGetClient_InvalidUUID_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")

	resp := doGet(t, h.URL("/api/v1/clients/not-a-uuid"))
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestGetClient_RouteManager_ReturnsClientWithoutActiveContracts(t *testing.T) {
	tenantID := seedTenant(t, "get-rm", freshTenantCNPJ())
	userID := seedUser(t, tenantID)

	admin := newHarnessForTenant(t, tenantID, userID, "tenant_admin")
	clientID := admin.createClient("factory-a", validClientCNPJ)
	admin.createContract(clientID, "C-0001", "closed_contract", 10.0, "2026-01-01")

	rm := newHarnessForTenant(t, tenantID, userID, "route_manager")
	resp := doGet(t, rm.URL("/api/v1/clients/"+clientID))
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	data := decodeData(t, resp)
	assert.Equal(t, clientID, data["id"])
	_, hasContracts := data["active_contracts"]
	assert.False(t, hasContracts, "route_manager must not receive embedded active_contracts")
}

func TestListClients_FinanceRole_Allowed(t *testing.T) {
	tenantID := seedTenant(t, "list-fin", freshTenantCNPJ())
	userID := seedUser(t, tenantID)

	admin := newHarnessForTenant(t, tenantID, userID, "tenant_admin")
	admin.createClient("factory-a", validClientCNPJ)

	fin := newHarnessForTenant(t, tenantID, userID, "finance")
	resp := doGet(t, fin.URL("/api/v1/clients?page=1&per_page=10"))
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	items, _ := decodePaginatedBody(t, resp)
	assert.NotEmpty(t, items)
}

func TestPatchClientStatus_InvalidStatus_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)

	resp := doPatch(t, h.URL("/api/v1/clients/"+clientID+"/status"),
		map[string]any{"status": "paused"})
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestListContractVersions_InvalidContractUUID_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")

	resp := doGet(t, h.URL("/api/v1/revenue-contracts/not-a-uuid/versions"))
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestListContractCoverage_InvalidContractUUID_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")

	resp := doGet(t, h.URL("/api/v1/revenue-contracts/not-a-uuid/coverage"))
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestGetRevenueContract_NotFound_404(t *testing.T) {
	h := newHarness(t, "tenant_admin")

	resp := doGet(t, h.URL("/api/v1/revenue-contracts/"+uuid.New().String()))
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

// ─── Contract creation tests ────────────────────────────────────────────────

func TestCreateContract_HappyPath_NoRoutes_PortNotCalled(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)

	resp := doPost(t, h.URL("/api/v1/clients/"+clientID+"/revenue-contracts"),
		map[string]any{
			"code":           "C-FACTORY-A-0001",
			"modality":       "closed_contract",
			"global_value":   100.50,
			"effective_from": "2026-01-01",
			"contracted_route_count":     closedContractMotorFields()["contracted_route_count"],
			"allowed_vehicle_categories": closedContractMotorFields()["allowed_vehicle_categories"],
		})
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	data := decodeData(t, resp)
	assert.Equal(t, "C-FACTORY-A-0001", data["code"])
	assert.Equal(t, "closed_contract", data["modality"])
	assert.Equal(t, true, data["is_active"])
	require.NotNil(t, data["latest_version"])
	lv := data["latest_version"].(map[string]any)
	assert.Equal(t, "initial", lv["change_type"])
	assert.Equal(t, float64(1), lv["version_number"])
	assert.Equal(t, 100.50, lv["global_value"])

	_, hasCoverage := data["coverage"]
	assert.False(t, hasCoverage, "no route_ids → no coverage array")

	assert.Empty(t, h.spy.Calls(), "no routes attached → port must not be called")
}

func TestCreateContract_WithRoutes_OpensCoverageAndCallsPortActive(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)

	routeID := seedRoute(t, h.tenant, uuid.MustParse(clientID), "factory-a")

	data := h.createContract(clientID, "C-0001", "closed_contract", 80.0, "2026-01-01", routeID)

	covList, ok := data["coverage"].([]any)
	require.True(t, ok)
	require.Len(t, covList, 1)
	cov := covList[0].(map[string]any)
	assert.Equal(t, routeID.String(), cov["route_id"])
	assert.Equal(t, true, cov["is_active"])

	calls := h.spy.Calls()
	require.Len(t, calls, 1)
	assert.Equal(t, routeID, calls[0].RouteID)
	assert.Equal(t, domain.RouteOperationalStatusActive, calls[0].Status)
	assert.Equal(t, h.tenant, calls[0].TenantID)
}

func TestCreateContract_MissingCode_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)

	resp := doPost(t, h.URL("/api/v1/clients/"+clientID+"/revenue-contracts"),
		map[string]any{
			"modality":                   "closed_contract",
			"global_value":               10.0,
			"effective_from":             "2026-01-01",
			"contracted_route_count":     closedContractMotorFields()["contracted_route_count"],
			"allowed_vehicle_categories": closedContractMotorFields()["allowed_vehicle_categories"],
		})
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.Equal(t, "VALIDATION_FAILED", decodeErrorCode(t, resp))
}

func TestCreateContract_DuplicateCode_SameTenant_422(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)

	h.createContract(clientID, "C-DUP-01", "closed_contract", 50.0, "2026-01-01")

	// Same tenant + same code → 422 DUPLICATE_CONTRACT_CODE.
	resp := doPost(t, h.URL("/api/v1/clients/"+clientID+"/revenue-contracts"),
		map[string]any{
			"code":                       "C-DUP-01",
			"modality":                   "closed_contract",
			"global_value":               60.0,
			"effective_from":             "2026-02-01",
			"contracted_route_count":     closedContractMotorFields()["contracted_route_count"],
			"allowed_vehicle_categories": closedContractMotorFields()["allowed_vehicle_categories"],
		})
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	assert.Equal(t, "DUPLICATE_CONTRACT_CODE", decodeErrorCode(t, resp))
}

func TestCreateContract_DuplicateCodeAcrossTenants_Allowed(t *testing.T) {
	// Tenant 1
	h1 := newHarness(t, "tenant_admin")
	c1 := h1.createClient("factory-a", validClientCNPJ)
	h1.createContract(c1, "C-ABC-001", "closed_contract", 50.0, "2026-01-01")

	// Tenant 2 can re-use the same code (codes are unique PER TENANT).
	h2 := newHarness(t, "tenant_admin")
	c2 := h2.createClient("factory-a", validClientCNPJ)
	h2.createContract(c2, "C-ABC-001", "closed_contract", 75.0, "2026-01-01")
}

func TestCreateContract_ModalityNotSupported_422(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)

	cases := []struct {
		name     string
		modality string
		body     map[string]any
	}{
		{
			name:     "per_passenger",
			modality: "per_passenger",
			body: map[string]any{
				"code": "C-PP-01", "modality": "per_passenger", "unit_value": 10.0, "effective_from": "2026-01-01",
			},
		},
		{
			name:     "fixed_route",
			modality: "fixed_route",
			body: map[string]any{
				"code": "C-FR-01", "modality": "fixed_route", "unit_value": 10.0, "effective_from": "2026-01-01",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := doPost(t, h.URL("/api/v1/clients/"+clientID+"/revenue-contracts"), tc.body)
			defer resp.Body.Close()
			require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
			assert.Equal(t, "MODALITY_NOT_SUPPORTED", decodeErrorCode(t, resp))
		})
	}
}

func TestCreateContract_InvalidValues_ClosedUsingUnit_422(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)

	resp := doPost(t, h.URL("/api/v1/clients/"+clientID+"/revenue-contracts"),
		map[string]any{
			"code":                       "C-CC-01",
			"modality":                   "closed_contract",
			"unit_value":                 500.0, // wrong field for closed_contract
			"effective_from":             "2026-01-01",
			"contracted_route_count":     closedContractMotorFields()["contracted_route_count"],
			"allowed_vehicle_categories": closedContractMotorFields()["allowed_vehicle_categories"],
		})
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	assert.Equal(t, "INVALID_CONTRACT_VALUES", decodeErrorCode(t, resp))
}

func TestCreateContract_MissingValue_422(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)

	resp := doPost(t, h.URL("/api/v1/clients/"+clientID+"/revenue-contracts"),
		map[string]any{
			"code":                       "C-NOVAL",
			"modality":                   "closed_contract",
			"effective_from":             "2026-01-01",
			"contracted_route_count":     closedContractMotorFields()["contracted_route_count"],
			"allowed_vehicle_categories": closedContractMotorFields()["allowed_vehicle_categories"],
		})
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	assert.Equal(t, "ADDENDUM_VALUE_REQUIRED", decodeErrorCode(t, resp))
}

func TestCreateContract_RouteAlreadyCovered_422(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)
	routeID := seedRoute(t, h.tenant, uuid.MustParse(clientID), "factory-a")

	h.createContract(clientID, "C-0001", "closed_contract", 10.0, "2026-01-01", routeID)

	// Second contract on the same route → 422 ROUTE_ALREADY_COVERED.
	resp := doPost(t, h.URL("/api/v1/clients/"+clientID+"/revenue-contracts"),
		map[string]any{
			"code":                       "C-0002",
			"modality":                   "closed_contract",
			"global_value":               20.0,
			"effective_from":             "2026-02-01",
			"route_ids":                  []string{routeID.String()},
			"contracted_route_count":     closedContractMotorFields()["contracted_route_count"],
			"allowed_vehicle_categories": closedContractMotorFields()["allowed_vehicle_categories"],
		})
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	assert.Equal(t, "ROUTE_ALREADY_COVERED", decodeErrorCode(t, resp))
}

// ─── Suggest contract code ──────────────────────────────────────────────────

func TestSuggestContractCode_FollowsPattern(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("fabrica-x", validClientCNPJ)

	resp := doGet(t, h.URL("/api/v1/clients/"+clientID+"/revenue-contracts/suggest-code"))
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	data := decodeData(t, resp)
	code, _ := data["suggested_code"].(string)
	// Sequencer preserves the slug case (client slug is lowercase kebab-case by RN-03.1).
	// The operator may still edit the suggestion before submission.
	assert.Regexp(t, `^C-fabrica-fabrica-x-\d{5}$`, code, "suggested code must follow C-<slug>-<NNNNN>")
}

// ─── Listing & terminate ─────────────────────────────────────────────────────

func TestListContracts_IncludeHistoryFalse_ExcludesTerminated(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)

	c1 := h.createContract(clientID, "C-ACTIVE", "closed_contract", 10.0, "2026-01-01")
	c2 := h.createContract(clientID, "C-TERM", "closed_contract", 1000.0, "2026-01-01")

	// Terminate c2.
	delResp := doDelete(t, h.URL("/api/v1/revenue-contracts/"+c2["id"].(string)),
		map[string]any{"effective_until": "2026-02-01"})
	delResp.Body.Close()
	require.Equal(t, http.StatusNoContent, delResp.StatusCode)

	// include_history=false → only the active one.
	listResp := doGet(t, h.URL("/api/v1/clients/"+clientID+"/revenue-contracts"))
	defer listResp.Body.Close()
	require.Equal(t, http.StatusOK, listResp.StatusCode)
	items := decodeDataList(t, listResp)
	require.Len(t, items, 1)
	got := items[0].(map[string]any)
	assert.Equal(t, c1["id"], got["id"])
	assert.Equal(t, true, got["is_active"])

	// include_history=true → both contracts.
	listResp2 := doGet(t, h.URL("/api/v1/clients/"+clientID+"/revenue-contracts?include_history=true"))
	defer listResp2.Body.Close()
	require.Equal(t, http.StatusOK, listResp2.StatusCode)
	items2 := decodeDataList(t, listResp2)
	assert.Len(t, items2, 2)
}

func TestTerminateContract_ClosesCoveragesAndCallsPort_InactivePending(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)
	routeID := seedRoute(t, h.tenant, uuid.MustParse(clientID), "factory-a")
	contract := h.createContract(clientID, "C-0001", "closed_contract", 10.0, "2026-01-01", routeID)

	// Reset spy (create already called it once with "active").
	activeBefore := h.spy.Calls()
	require.Len(t, activeBefore, 1)
	assert.Equal(t, domain.RouteOperationalStatusActive, activeBefore[0].Status)

	delResp := doDelete(t, h.URL("/api/v1/revenue-contracts/"+contract["id"].(string)),
		map[string]any{"effective_until": "2026-03-01"})
	delResp.Body.Close()
	require.Equal(t, http.StatusNoContent, delResp.StatusCode)

	calls := h.spy.Calls()
	require.Len(t, calls, 2)
	assert.Equal(t, domain.RouteOperationalStatusInactivePending, calls[1].Status)
	assert.Equal(t, routeID, calls[1].RouteID)

	// Get contract → is_active false, effective_until set.
	getResp := doGet(t, h.URL("/api/v1/revenue-contracts/"+contract["id"].(string)))
	defer getResp.Body.Close()
	require.Equal(t, http.StatusOK, getResp.StatusCode)
	gotten := decodeData(t, getResp)
	assert.Equal(t, false, gotten["is_active"])
	assert.Equal(t, "2026-03-01", gotten["effective_until"])
}

func TestTerminateContract_AlreadyTerminated_422(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)
	contract := h.createContract(clientID, "C-0001", "closed_contract", 10.0, "2026-01-01")

	first := doDelete(t, h.URL("/api/v1/revenue-contracts/"+contract["id"].(string)),
		map[string]any{"effective_until": "2026-02-01"})
	first.Body.Close()
	require.Equal(t, http.StatusNoContent, first.StatusCode)

	second := doDelete(t, h.URL("/api/v1/revenue-contracts/"+contract["id"].(string)),
		map[string]any{"effective_until": "2026-03-01"})
	defer second.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, second.StatusCode)
	assert.Equal(t, "CONTRACT_ALREADY_TERMINATED", decodeErrorCode(t, second))
}

// ─── Addendums ───────────────────────────────────────────────────────────────

func TestAppendValueChange_Validation(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)
	contract := h.createContract(clientID, "C-0001", "closed_contract", 10.0, "2026-01-01")

	t.Run("missing value → 422 ADDENDUM_VALUE_REQUIRED", func(t *testing.T) {
		resp := doPost(t, h.URL("/api/v1/revenue-contracts/"+contract["id"].(string)+"/versions"),
			map[string]any{
				"effective_from": "2026-02-01",
			})
		defer resp.Body.Close()
		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		assert.Equal(t, "ADDENDUM_VALUE_REQUIRED", decodeErrorCode(t, resp))
	})

	t.Run("happy append", func(t *testing.T) {
		resp := doPost(t, h.URL("/api/v1/revenue-contracts/"+contract["id"].(string)+"/versions"),
			map[string]any{
				"effective_from": "2026-02-01",
				"global_value":   15.0,
				"notes":          "price bump",
			})
		defer resp.Body.Close()
		require.Equal(t, http.StatusCreated, resp.StatusCode)
		data := decodeData(t, resp)
		assert.Equal(t, float64(2), data["version_number"])
		assert.Equal(t, "value_change", data["change_type"])
		assert.Equal(t, 15.0, data["global_value"])
	})

	t.Run("effective_from must be after latest → 422", func(t *testing.T) {
		resp := doPost(t, h.URL("/api/v1/revenue-contracts/"+contract["id"].(string)+"/versions"),
			map[string]any{
				"effective_from": "2026-01-15", // before the last version (2026-02-01)
				"global_value":   20.0,
			})
		defer resp.Body.Close()
		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		assert.Equal(t, "ADDENDUM_EFFECTIVE_FROM_INVALID", decodeErrorCode(t, resp))
	})
}

func TestListContractVersions_ReturnsInitialAndAppended(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)
	contract := h.createContract(clientID, "C-0001", "closed_contract", 10.0, "2026-01-01")

	appendResp := doPost(t, h.URL("/api/v1/revenue-contracts/"+contract["id"].(string)+"/versions"),
		map[string]any{
			"effective_from": "2026-02-01",
			"global_value":   15.0,
		})
	appendResp.Body.Close()
	require.Equal(t, http.StatusCreated, appendResp.StatusCode)

	listResp := doGet(t, h.URL("/api/v1/revenue-contracts/"+contract["id"].(string)+"/versions"))
	defer listResp.Body.Close()
	require.Equal(t, http.StatusOK, listResp.StatusCode)

	items := decodeDataList(t, listResp)
	require.Len(t, items, 2)
	v1 := items[0].(map[string]any)
	v2 := items[1].(map[string]any)
	assert.Equal(t, float64(1), v1["version_number"])
	assert.Equal(t, "initial", v1["change_type"])
	assert.Equal(t, float64(2), v2["version_number"])
	assert.Equal(t, "value_change", v2["change_type"])
	assert.Equal(t, 15.0, v2["global_value"])
}

// ─── Coverage: attach / detach ───────────────────────────────────────────────

func TestAttachRoute_OpensCoverageAndCallsPortActive(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)
	contract := h.createContract(clientID, "C-0001", "closed_contract", 10.0, "2026-01-01")
	routeID := seedRoute(t, h.tenant, uuid.MustParse(clientID), "factory-a")

	resp := doPost(t, h.URL("/api/v1/revenue-contracts/"+contract["id"].(string)+"/coverage"),
		map[string]any{
			"route_id":       routeID.String(),
			"effective_from": "2026-02-01",
			"global_value":   25.0,
		})
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	data := decodeData(t, resp)
	v := data["version"].(map[string]any)
	cov := data["coverage"].(map[string]any)
	assert.Equal(t, "route_added", v["change_type"])
	assert.Equal(t, routeID.String(), v["route_id"])
	assert.Equal(t, routeID.String(), cov["route_id"])
	assert.Equal(t, true, cov["is_active"])

	calls := h.spy.Calls()
	require.Len(t, calls, 1)
	assert.Equal(t, domain.RouteOperationalStatusActive, calls[0].Status)
	assert.Equal(t, routeID, calls[0].RouteID)
}

func TestListContractCoverage_ActiveOnlyAndHistory(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)
	contract := h.createContract(clientID, "C-0001", "closed_contract", 10.0, "2026-01-01")
	routeID := seedRoute(t, h.tenant, uuid.MustParse(clientID), "factory-a")

	attachResp := doPost(t, h.URL("/api/v1/revenue-contracts/"+contract["id"].(string)+"/coverage"),
		map[string]any{
			"route_id":       routeID.String(),
			"effective_from": "2026-02-01",
			"global_value":   25.0,
		})
	attachResp.Body.Close()
	require.Equal(t, http.StatusCreated, attachResp.StatusCode)

	activeResp := doGet(t, h.URL("/api/v1/revenue-contracts/"+contract["id"].(string)+"/coverage"))
	defer activeResp.Body.Close()
	require.Equal(t, http.StatusOK, activeResp.StatusCode)
	activeItems := decodeDataList(t, activeResp)
	require.Len(t, activeItems, 1)
	assert.Equal(t, true, activeItems[0].(map[string]any)["is_active"])

	detachResp := doDelete(t, h.URL("/api/v1/revenue-contracts/"+contract["id"].(string)+"/coverage/"+routeID.String()),
		map[string]any{
			"effective_from": "2026-03-01",
			"global_value":   15.0,
		})
	detachResp.Body.Close()
	require.Equal(t, http.StatusOK, detachResp.StatusCode)

	closedResp := doGet(t, h.URL("/api/v1/revenue-contracts/"+contract["id"].(string)+"/coverage"))
	defer closedResp.Body.Close()
	require.Equal(t, http.StatusOK, closedResp.StatusCode)
	assert.Empty(t, decodeDataList(t, closedResp))

	historyResp := doGet(t, h.URL("/api/v1/revenue-contracts/"+contract["id"].(string)+"/coverage?include_history=true"))
	defer historyResp.Body.Close()
	require.Equal(t, http.StatusOK, historyResp.StatusCode)
	historyItems := decodeDataList(t, historyResp)
	assert.GreaterOrEqual(t, len(historyItems), 1)
}

func TestAttachRoute_AlreadyCoveredByAnotherContract_422(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)
	routeID := seedRoute(t, h.tenant, uuid.MustParse(clientID), "factory-a")

	// First contract covers the route.
	h.createContract(clientID, "C-0001", "closed_contract", 10.0, "2026-01-01", routeID)

	// Second contract on the same client, no routes.
	c2 := h.createContract(clientID, "C-0002", "closed_contract", 12.0, "2026-02-01")

	// Attach the same route to the second contract → 422.
	resp := doPost(t, h.URL("/api/v1/revenue-contracts/"+c2["id"].(string)+"/coverage"),
		map[string]any{
			"route_id":       routeID.String(),
			"effective_from": "2026-03-01",
			"global_value":   50.0,
		})
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	assert.Equal(t, "ROUTE_ALREADY_COVERED", decodeErrorCode(t, resp))
}

func TestDetachRoute_ClosesCoverageAndCallsPort_InactivePending(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)
	routeID := seedRoute(t, h.tenant, uuid.MustParse(clientID), "factory-a")

	contract := h.createContract(clientID, "C-0001", "closed_contract", 10.0, "2026-01-01", routeID)
	// wait: create already emitted 1 call (Active).
	require.Len(t, h.spy.Calls(), 1)

	resp := doDelete(t, h.URL("/api/v1/revenue-contracts/"+contract["id"].(string)+"/coverage/"+routeID.String()),
		map[string]any{
			"effective_from": "2026-03-01",
			"global_value":   15.0,
			"notes":          "bye",
		})
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	version := decodeData(t, resp)
	assert.Equal(t, "route_removed", version["change_type"])
	assert.Equal(t, routeID.String(), version["route_id"])

	calls := h.spy.Calls()
	require.Len(t, calls, 2)
	assert.Equal(t, domain.RouteOperationalStatusInactivePending, calls[1].Status)
}

func TestDetachRoute_NotCovered_404(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)
	contract := h.createContract(clientID, "C-0001", "closed_contract", 10.0, "2026-01-01")
	// route exists but is NOT attached to the contract.
	routeID := seedRoute(t, h.tenant, uuid.MustParse(clientID), "factory-a")

	resp := doDelete(t, h.URL("/api/v1/revenue-contracts/"+contract["id"].(string)+"/coverage/"+routeID.String()),
		map[string]any{
			"effective_from": "2026-02-01",
			"global_value":   15.0,
		})
	defer resp.Body.Close()
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Equal(t, "ROUTE_NOT_COVERED_BY_CONTRACT", decodeErrorCode(t, resp))
}

// ─── Route helper ────────────────────────────────────────────────────────────

func TestRouteRevenueContract_ActiveAnd404(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	clientID := h.createClient("factory-a", validClientCNPJ)
	routeID := seedRoute(t, h.tenant, uuid.MustParse(clientID), "factory-a")

	// Unbound route → 404.
	r0 := doGet(t, h.URL("/api/v1/routes/"+routeID.String()+"/revenue-contract"))
	assert.Equal(t, http.StatusNotFound, r0.StatusCode)
	r0.Body.Close()

	// Attach via a contract and re-query.
	contract := h.createContract(clientID, "C-0001", "closed_contract", 10.0, "2026-01-01", routeID)

	r1 := doGet(t, h.URL("/api/v1/routes/"+routeID.String()+"/revenue-contract"))
	defer r1.Body.Close()
	require.Equal(t, http.StatusOK, r1.StatusCode)

	cov := decodeData(t, r1)
	assert.Equal(t, routeID.String(), cov["route_id"])
	assert.Equal(t, contract["id"], cov["contract_id"])
	assert.Equal(t, true, cov["is_active"])
}

// ─── RBAC / visibility ───────────────────────────────────────────────────────

func TestVisibility_FinanceSeesValues_RouteManagerDoesNot(t *testing.T) {
	tenantID := seedTenant(t, "rbac", freshTenantCNPJ())
	userID := seedUser(t, tenantID)

	// Create a client + contract through tenant_admin.
	admin := newHarnessForTenant(t, tenantID, userID, "tenant_admin")
	clientID := admin.createClient("factory-a", validClientCNPJ)
	admin.createContract(clientID, "C-0001", "closed_contract", 42.0, "2026-01-01")

	// route_manager view: contracts are listed, but values are hidden.
	rm := newHarnessForTenant(t, tenantID, userID, "route_manager")
	listResp := doGet(t, rm.URL("/api/v1/clients/"+clientID+"/revenue-contracts"))
	defer listResp.Body.Close()
	require.Equal(t, http.StatusOK, listResp.StatusCode)
	items := decodeDataList(t, listResp)
	require.Len(t, items, 1)
	c := items[0].(map[string]any)
	if lv, ok := c["latest_version"].(map[string]any); ok {
		_, hasUnit := lv["unit_value"]
		_, hasGlobal := lv["global_value"]
		assert.False(t, hasUnit, "route_manager must not see unit_value in latest_version")
		assert.False(t, hasGlobal, "route_manager must not see global_value in latest_version")
	}

	// finance view: values are visible.
	fin := newHarnessForTenant(t, tenantID, userID, "finance")
	finResp := doGet(t, fin.URL("/api/v1/clients/"+clientID+"/revenue-contracts"))
	defer finResp.Body.Close()
	require.Equal(t, http.StatusOK, finResp.StatusCode)
	finItems := decodeDataList(t, finResp)
	require.Len(t, finItems, 1)
	f := finItems[0].(map[string]any)
	lv := f["latest_version"].(map[string]any)
	assert.Equal(t, 42.0, lv["global_value"])
}

func TestRouteManager_CannotCreateOrTerminateContracts_403(t *testing.T) {
	tenantID := seedTenant(t, "rbac-rm", freshTenantCNPJ())
	userID := seedUser(t, tenantID)

	admin := newHarnessForTenant(t, tenantID, userID, "tenant_admin")
	clientID := admin.createClient("factory-a", validClientCNPJ)
	contract := admin.createContract(clientID, "C-0001", "closed_contract", 10.0, "2026-01-01")

	rm := newHarnessForTenant(t, tenantID, userID, "route_manager")

	// Create
	createResp := doPost(t, rm.URL("/api/v1/clients/"+clientID+"/revenue-contracts"),
		map[string]any{
			"code":                       "C-FORBIDDEN",
			"modality":                   "closed_contract",
			"global_value":               1.0,
			"effective_from":             "2026-02-01",
			"contracted_route_count":     closedContractMotorFields()["contracted_route_count"],
			"allowed_vehicle_categories": closedContractMotorFields()["allowed_vehicle_categories"],
		})
	createResp.Body.Close()
	require.Equal(t, http.StatusForbidden, createResp.StatusCode)

	// Terminate
	delResp := doDelete(t, rm.URL("/api/v1/revenue-contracts/"+contract["id"].(string)),
		map[string]any{"effective_until": "2026-02-01"})
	delResp.Body.Close()
	require.Equal(t, http.StatusForbidden, delResp.StatusCode)
}

// ─── Tenant isolation sanity test ────────────────────────────────────────────

func TestTenantIsolation_ContractsScopedToTenant(t *testing.T) {
	tenantA := seedTenant(t, "iso-a", freshTenantCNPJ())
	userA := seedUser(t, tenantA)
	tenantB := seedTenant(t, "iso-b", freshTenantCNPJ())
	userB := seedUser(t, tenantB)

	a := newHarnessForTenant(t, tenantA, userA, "tenant_admin")
	cA := a.createClient("factory-a", validClientCNPJ)
	a.createContract(cA, "C-001", "closed_contract", 11.0, "2026-01-01")

	b := newHarnessForTenant(t, tenantB, userB, "tenant_admin")

	// Tenant B tries to GET tenant A's client → 404 (client does not exist in B's scope).
	getResp := doGet(t, b.URL("/api/v1/clients/"+cA))
	getResp.Body.Close()
	assert.Equal(t, http.StatusNotFound, getResp.StatusCode)

	// Listing contracts of a foreign clientID is scoped by tenant_id, so the result
	// is simply an empty array (200) — never tenant A's data.
	listResp := doGet(t, b.URL("/api/v1/clients/"+cA+"/revenue-contracts"))
	defer listResp.Body.Close()
	require.Equal(t, http.StatusOK, listResp.StatusCode)
	items := decodeDataList(t, listResp)
	assert.Empty(t, items, "tenant B must not see tenant A's contracts")
}

// ─── Sanity: seed data layer compiles ────────────────────────────────────────

// Prevent "unused" import / lint noise for constants or packages that may only
// become relevant in future test additions.
var (
	_ = strconv.Itoa
	_ = tenantCNPJ1
	_ = tenantCNPJ2
	_ = tenantCNPJ3
	_ = context.Background
)
