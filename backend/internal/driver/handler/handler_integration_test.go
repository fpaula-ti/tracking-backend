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
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"

	driverapp "github.com/FlavioVilaca/tracking/internal/driver/application"
	driverdomain "github.com/FlavioVilaca/tracking/internal/driver/domain"
	driverhandler "github.com/FlavioVilaca/tracking/internal/driver/handler"
	driverinfra "github.com/FlavioVilaca/tracking/internal/driver/infrastructure"
	identityapp "github.com/FlavioVilaca/tracking/internal/identity/application"
	identityinfra "github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
	platformintegrationtest "github.com/FlavioVilaca/tracking/internal/platform/integrationtest"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

var (
	sharedPool        *pgxpool.Pool
	sharedPermCache   *identityinfra.InMemoryPermissionCache
	sharedContainer   testcontainers.Container
	tenantCNPJCounter int64
	docCounter        int64
	plateCounter      int32
)

func TestMain(m *testing.M) {
	ctx := context.Background()

	pool, container, err := platformintegrationtest.StartPostgresContainer(ctx)
	if err != nil {
		log.Printf("skipping driver handler integration tests: %v", err)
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
	t   *testing.T
	srv *httptest.Server
	tenant,
	user uuid.UUID
}

func freshTenantCNPJ() string {
	n := atomic.AddInt64(&tenantCNPJCounter, 1)
	return fmt.Sprintf("99%012d", n)
}

func freshDocument() string {
	n := atomic.AddInt64(&docCounter, 1)
	return fmt.Sprintf("%011d", n%100000000000)
}

func freshPlate() string {
	n := atomic.AddInt32(&plateCounter, 1)
	return fmt.Sprintf("DRV%04d", n%10000)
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
	tenantID := seedTenant(t, "drv-"+role, freshTenantCNPJ())
	userID := seedUser(t, tenantID)
	return newHarnessForTenant(t, tenantID, userID, role)
}

func newHarnessForTenant(t *testing.T, tenantID, userID uuid.UUID, role string) *harness {
	t.Helper()
	credRepo := identityinfra.NewDriverCredentialsRepository(sharedPool)
	refreshRepo := identityinfra.NewRefreshTokenRepository(sharedPool)
	userRepo := identityinfra.NewUserRepository(sharedPool)
	driverRepo := driverinfra.NewRepository(sharedPool)
	adminReset := identityapp.NewAdminDriverResetPasswordUseCase(credRepo, refreshRepo)

	h := driverhandler.New(
		driverapp.NewCreateDriverUseCase(driverRepo, userRepo, credRepo),
		driverapp.NewGetDriverUseCase(driverRepo),
		driverapp.NewListDriversUseCase(driverRepo),
		driverapp.NewUpdateDriverUseCase(driverRepo),
		driverapp.NewPatchDriverStatusUseCase(driverRepo),
		driverapp.NewResetDriverPasswordUseCase(driverRepo, adminReset),
		driverapp.NewRegeneratePersonalCodeUseCase(driverRepo, credRepo),
		sharedPermCache,
	)

	r := chi.NewRouter()
	r.Use(makeAuthMiddleware(tenantID, userID, role))
	r.Mount("/api/v1/drivers", h.Routes())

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

func decodeListBody(t *testing.T, resp *http.Response) (items []any, meta map[string]any) {
	t.Helper()
	var result map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
	items, ok := result["data"].([]any)
	require.True(t, ok, "data is not list: %T", result["data"])
	meta, ok = result["meta"].(map[string]any)
	require.True(t, ok, "missing meta: %v", result)
	return items, meta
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

func freshDriverEmail() string {
	return fmt.Sprintf("driver-%s@test.com", uuid.New())
}

func driverBody(name string, extra ...map[string]any) map[string]any {
	body := map[string]any{
		"name":     name,
		"document": freshDocument(),
		"phone":    "11987654321",
		"email":    freshDriverEmail(),
	}
	if len(extra) > 0 {
		for k, v := range extra[0] {
			body[k] = v
		}
	}
	return body
}

func (h *harness) createDriver(name string, extra ...map[string]any) (driverID uuid.UUID, personalCode string) {
	h.t.Helper()
	body := driverBody(name, extra...)
	resp := doJSON(h.t, http.MethodPost, h.URL("/api/v1/drivers"), body)
	defer resp.Body.Close()
	require.Equalf(h.t, http.StatusCreated, resp.StatusCode, "create driver %s", name)
	data := decodeData(h.t, resp)
	pc, _ := data["personal_code"].(string)
	dr := data["driver"].(map[string]any)
	return uuid.MustParse(dr["id"].(string)), pc
}

func seedVehicleRow(t *testing.T, tenantID uuid.UUID, plate string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := sharedPool.Exec(context.Background(),
		`INSERT INTO vehicles (id, tenant_id, license_plate, passenger_capacity, status)
		 VALUES ($1, $2, $3, 10, 'active')`,
		id, tenantID, plate,
	)
	require.NoError(t, err)
	return id
}

func seedPublishedRoute(t *testing.T, tenantID, vehicleID, driverID uuid.UUID) {
	t.Helper()
	routeID := uuid.New()
	_, err := sharedPool.Exec(context.Background(),
		`INSERT INTO routes (id, tenant_id, vehicle_id, driver_id, internal_code, code, name, arrival_deadline, status)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, 'Route 1', '08:00', 'published')`,
		routeID, tenantID, vehicleID, driverID, fmt.Sprintf("R-%s-1", tenantID.String()[:8]),
		fmt.Sprintf("ROUTE-%s", routeID.String()[:8]),
	)
	require.NoError(t, err)
}

// ─── Create / existing tests ─────────────────────────────────────────────────

func TestCreateDriver_HappyPath_MultiTable(t *testing.T) {
	h := newHarness(t, "tenant_admin")

	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/drivers"), driverBody("João Motorista"))
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	created := decodeData(t, resp)
	pc, ok := created["personal_code"].(string)
	require.True(t, ok)
	require.Len(t, pc, 6)

	dr := created["driver"].(map[string]any)
	did := uuid.MustParse(dr["id"].(string))
	uid := uuid.MustParse(dr["user_id"].(string))

	ctx := context.Background()
	var nUsers, nCreds, nRoles, nDrivers int64
	require.NoError(t, sharedPool.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE id = $1`, uid).Scan(&nUsers))
	require.NoError(t, sharedPool.QueryRow(ctx, `SELECT COUNT(*) FROM driver_credentials WHERE user_id = $1`, uid).Scan(&nCreds))
	require.NoError(t, sharedPool.QueryRow(ctx, `SELECT COUNT(*) FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = $1 AND r.name = 'driver'`, uid).Scan(&nRoles))
	require.NoError(t, sharedPool.QueryRow(ctx, `SELECT COUNT(*) FROM drivers WHERE id = $1 AND tenant_id = $2`, did, h.tenant).Scan(&nDrivers))
	assert.EqualValues(t, 1, nUsers)
	assert.EqualValues(t, 1, nCreds)
	assert.EqualValues(t, 1, nRoles)
	assert.EqualValues(t, 1, nDrivers)

	var temp bool
	require.NoError(t, sharedPool.QueryRow(ctx, `SELECT temp_password FROM driver_credentials WHERE user_id = $1`, uid).Scan(&temp))
	assert.True(t, temp)
}

func TestCreateDriver_DuplicateDocumentSecondRequest(t *testing.T) {
	h := newHarness(t, "tenant_admin")

	doc := freshDocument()
	b1 := driverBody("A", map[string]any{"document": doc})
	r1 := doJSON(t, http.MethodPost, h.URL("/api/v1/drivers"), b1)
	require.Equal(t, http.StatusCreated, r1.StatusCode)
	r1.Body.Close()

	var userCountAfterFirst int64
	require.NoError(t, sharedPool.QueryRow(context.Background(), `SELECT COUNT(*) FROM users`).Scan(&userCountAfterFirst))

	b2 := driverBody("B", map[string]any{"document": doc})
	r2 := doJSON(t, http.MethodPost, h.URL("/api/v1/drivers"), b2)
	defer r2.Body.Close()
	require.Equal(t, http.StatusConflict, r2.StatusCode)

	var userCountAfterSecond int64
	require.NoError(t, sharedPool.QueryRow(context.Background(), `SELECT COUNT(*) FROM users`).Scan(&userCountAfterSecond))
	assert.Equal(t, userCountAfterFirst, userCountAfterSecond, "failed create must not leave orphan users")
}

func TestCreateDriver_InvalidJSON_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	req, err := http.NewRequest(http.MethodPost, h.URL("/api/v1/drivers"), bytes.NewReader([]byte("{")))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestCreateDriver_MissingRequiredFields_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/drivers"), map[string]any{"name": "Incomplete"})
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestCreateDriver_InvalidCPF_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/drivers"), driverBody("Bad CPF", map[string]any{
		"document": "123",
	}))
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestPatchDriverInactive_RevokesRefreshTokens(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	did, _ := h.createDriver("Tok")

	var uid uuid.UUID
	require.NoError(t, sharedPool.QueryRow(context.Background(),
		`SELECT user_id FROM drivers WHERE id = $1`, did).Scan(&uid))

	rtid := uuid.New()
	_, err := sharedPool.Exec(context.Background(),
		`INSERT INTO refresh_tokens (id, user_id, token_hash, role, expires_at) VALUES ($1,$2,$3,'driver', now() + interval '1 day')`,
		rtid, uid, "deadbeefhashfortest",
	)
	require.NoError(t, err)

	patch := doJSON(t, http.MethodPatch, h.URL("/api/v1/drivers/"+did.String()), map[string]any{"status": "inactive"})
	defer patch.Body.Close()
	require.Equal(t, http.StatusOK, patch.StatusCode)

	var revoked *time.Time
	require.NoError(t, sharedPool.QueryRow(context.Background(),
		`SELECT revoked_at FROM refresh_tokens WHERE id = $1`, rtid).Scan(&revoked))
	require.NotNil(t, revoked)
}

func TestRBAC_ViewerCannotPatchStatus(t *testing.T) {
	h := newHarness(t, "viewer")
	resp := doJSON(t, http.MethodPatch, h.URL("/api/v1/drivers/"+uuid.New().String()), map[string]any{"status": "inactive"})
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func TestGetDriver_NoPersonalCodeInResponse(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	did, _ := h.createDriver("Detail")

	gr := doJSON(t, http.MethodGet, h.URL("/api/v1/drivers/"+did.String()), nil)
	defer gr.Body.Close()
	require.Equal(t, http.StatusOK, gr.StatusCode)
	detail := decodeData(t, gr)
	_, hasPC := detail["personal_code"]
	assert.False(t, hasPC)
	assert.Equal(t, "Detail", detail["name"])
}

// ─── List / get / update ─────────────────────────────────────────────────────

func TestListDrivers_PaginatedAndStatusFilter(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	h.createDriver("Active One")
	inactiveID, _ := h.createDriver("Inactive One")

	patch := doJSON(t, http.MethodPatch, h.URL("/api/v1/drivers/"+inactiveID.String()), map[string]any{"status": "inactive"})
	patch.Body.Close()
	require.Equal(t, http.StatusOK, patch.StatusCode)

	resp := doJSON(t, http.MethodGet, h.URL("/api/v1/drivers?page=1&per_page=10&status=active"), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	items, meta := decodeListBody(t, resp)
	assert.GreaterOrEqual(t, len(items), 1)
	for _, it := range items {
		row := it.(map[string]any)
		assert.Equal(t, "active", row["status"])
	}
	assert.Equal(t, float64(1), meta["page"])
}

func TestListDrivers_InvalidStatus_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	resp := doJSON(t, http.MethodGet, h.URL("/api/v1/drivers?status=unknown"), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestListDrivers_SearchQuery(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	doc := freshDocument()
	h.createDriver("Searchable Name", map[string]any{"document": doc})

	resp := doJSON(t, http.MethodGet, h.URL("/api/v1/drivers?q=Searchable"), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	items, _ := decodeListBody(t, resp)
	require.NotEmpty(t, items)
	found := false
	for _, it := range items {
		if it.(map[string]any)["name"] == "Searchable Name" {
			found = true
			break
		}
	}
	assert.True(t, found)
}

func TestGetDriver_NotFound_404(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	resp := doJSON(t, http.MethodGet, h.URL("/api/v1/drivers/"+uuid.New().String()), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestGetDriver_InvalidUUID_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	resp := doJSON(t, http.MethodGet, h.URL("/api/v1/drivers/not-a-uuid"), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestUpdateDriver_HappyPath(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	did, _ := h.createDriver("Before Update")

	resp := doJSON(t, http.MethodPut, h.URL("/api/v1/drivers/"+did.String()), map[string]any{
		"name": "After Update", "document": freshDocument(), "phone": "11999998888", "email": freshDriverEmail(),
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	data := decodeData(t, resp)
	assert.Equal(t, "After Update", data["name"])
}

func TestUpdateDriver_InvalidName_400(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	did, _ := h.createDriver("Keep Name")

	resp := doJSON(t, http.MethodPut, h.URL("/api/v1/drivers/"+did.String()), driverBody("Keep Name", map[string]any{"name": "   "}))
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestUpdateDriver_DuplicateDocument_409(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	doc1 := freshDocument()
	doc2 := freshDocument()
	id1, _ := h.createDriver("Driver A", map[string]any{"document": doc1})
	_, _ = h.createDriver("Driver B", map[string]any{"document": doc2})

	resp := doJSON(t, http.MethodPut, h.URL("/api/v1/drivers/"+id1.String()), driverBody("Driver A", map[string]any{"document": doc2}))
	defer resp.Body.Close()
	require.Equal(t, http.StatusConflict, resp.StatusCode)
	assert.Equal(t, "DUPLICATE_DOCUMENT", decodeErrorCode(t, resp))
}

func TestPatchDriverStatus_Reactivate(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	did, _ := h.createDriver("Reactivate Me")

	p1 := doJSON(t, http.MethodPatch, h.URL("/api/v1/drivers/"+did.String()), map[string]any{"status": "inactive"})
	p1.Body.Close()
	require.Equal(t, http.StatusOK, p1.StatusCode)

	p2 := doJSON(t, http.MethodPatch, h.URL("/api/v1/drivers/"+did.String()), map[string]any{"status": "active"})
	defer p2.Body.Close()
	require.Equal(t, http.StatusOK, p2.StatusCode)
	data := decodeData(t, p2)
	assert.Equal(t, "active", data["status"])
}

func TestPatchDriverStatus_SameStatus_422(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	did, _ := h.createDriver("Same Status")

	resp := doJSON(t, http.MethodPatch, h.URL("/api/v1/drivers/"+did.String()), map[string]any{"status": "active"})
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	assert.Equal(t, "INVALID_STATUS_TRANSITION", decodeErrorCode(t, resp))
}

func TestPatchDriverInactive_WithPlannedRoutesWarning(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	did, _ := h.createDriver("Planned Routes")
	vehicleID := seedVehicleRow(t, h.tenant, freshPlate())
	seedPublishedRoute(t, h.tenant, vehicleID, did)

	resp := doJSON(t, http.MethodPatch, h.URL("/api/v1/drivers/"+did.String()), map[string]any{"status": "inactive"})
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	data := decodeData(t, resp)
	warnings, ok := data["warnings"].([]any)
	require.True(t, ok)
	require.NotEmpty(t, warnings)
	assert.Equal(t, "driver_has_active_planned_routes", warnings[0])
}

func TestResetPassword_HappyPath(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	did, _ := h.createDriver("Reset PW")

	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/drivers/"+did.String()+"/reset-password"), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	data := decodeData(t, resp)
	pw, ok := data["temp_password"].(string)
	require.True(t, ok)
	require.Len(t, pw, 12)

	var temp bool
	var uid uuid.UUID
	require.NoError(t, sharedPool.QueryRow(context.Background(),
		`SELECT user_id FROM drivers WHERE id = $1`, did).Scan(&uid))
	require.NoError(t, sharedPool.QueryRow(context.Background(),
		`SELECT temp_password FROM driver_credentials WHERE user_id = $1`, uid).Scan(&temp))
	assert.True(t, temp)
}

func TestRegenerateCode_HappyPath(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	did, oldCode := h.createDriver("Regen Code")
	require.NotEmpty(t, oldCode)

	resp := doJSON(t, http.MethodPost, h.URL("/api/v1/drivers/"+did.String()+"/regenerate-code"), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	data := decodeData(t, resp)
	newCode, ok := data["personal_code"].(string)
	require.True(t, ok)
	require.Len(t, newCode, 6)
	assert.NotEqual(t, oldCode, newCode)
}

// ─── Repository edge cases (infrastructure coverage) ─────────────────────────

func TestRepository_ListClampsPaginationDefaults(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	h.createDriver("Paginate")

	repo := driverinfra.NewRepository(sharedPool)
	_, total, err := repo.List(context.Background(), driverdomain.DriverFilter{
		TenantID: h.tenant,
		Page:     0,
		Limit:    0,
	})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, total, 1)

	_, totalHigh, err := repo.List(context.Background(), driverdomain.DriverFilter{
		TenantID: h.tenant,
		Page:     1,
		Limit:    500,
	})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, totalHigh, 1)
}

func TestRepository_GetByUserID(t *testing.T) {
	h := newHarness(t, "tenant_admin")
	did, _ := h.createDriver("By User ID")
	repo := driverinfra.NewRepository(sharedPool)

	byID, err := repo.GetByID(context.Background(), h.tenant, did)
	require.NoError(t, err)

	got, err := repo.GetByUserID(context.Background(), h.tenant, byID.UserID)
	require.NoError(t, err)
	assert.Equal(t, did, got.ID)
}
