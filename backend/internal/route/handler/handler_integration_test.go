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

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"

	clientdomain "github.com/FlavioVilaca/tracking/internal/client/domain"
	identityinfra "github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
	passengerapp "github.com/FlavioVilaca/tracking/internal/passenger/application"
	passengerinfra "github.com/FlavioVilaca/tracking/internal/passenger/infrastructure"
	platformintegrationtest "github.com/FlavioVilaca/tracking/internal/platform/integrationtest"
	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
	routeadapter "github.com/FlavioVilaca/tracking/internal/route/adapter"
	routeapp "github.com/FlavioVilaca/tracking/internal/route/application"
	"github.com/FlavioVilaca/tracking/internal/route/domain"
	routehandler "github.com/FlavioVilaca/tracking/internal/route/handler"
	routeinfra "github.com/FlavioVilaca/tracking/internal/route/infrastructure"
)

const validCNPJTenant = "11222333000181"
const validCNPJOther = "07526557000100"

var (
	sharedPool          *pgxpool.Pool
	sharedContainer     testcontainers.Container
	routeTenantCNPJNext int64
)

var routeMigrations = []string{
	"../../../db/migrations/0001_create_tenants.up.sql",
	"../../../db/migrations/0002_create_auth_tables.up.sql",
	"../../../db/migrations/0003_create_credentials_tables.up.sql",
	"../../../db/migrations/0004_create_device_token_tables.up.sql",
	"../../../db/migrations/0005_create_clients_tables.up.sql",
	"../../../db/migrations/0006_create_vehicles_tables.up.sql",
	"../../../db/migrations/0007_create_drivers_tables.up.sql",
	"../../../db/migrations/0008_create_routes_tables.up.sql",
	"../../../db/migrations/0009_create_pickup_points_passengers.up.sql",
	"../../../db/migrations/0024_route_proposal_bag_osrm.up.sql",
	"../../../db/migrations/0038_motor_contract_vehicle.up.sql",
	"../../../db/migrations/0039_passengers_route_id_pickup_lifecycle.up.sql",
}

func TestMain(m *testing.M) {
	ctx := context.Background()
	pool, container, err := platformintegrationtest.StartPostgresContainer(ctx)
	if err != nil {
		log.Printf("skipping route handler integration tests: %v", err)
		os.Exit(0)
	}
	sharedContainer = container
	if err := platformintegrationtest.ApplyMigrations(ctx, pool, routeMigrations); err != nil {
		pool.Close()
		_ = container.Terminate(ctx)
		log.Fatalf("migrations: %v", err)
	}
	sharedPool = pool
	code := m.Run()
	pool.Close()
	_ = container.Terminate(ctx)
	os.Exit(code)
}

func freshRouteTenantCNPJ() string {
	n := atomic.AddInt64(&routeTenantCNPJNext, 1)
	return fmt.Sprintf("77%012d", n)
}

func makeAuthMiddleware(tenantID, userID uuid.UUID, role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := platformmw.WithTenantID(r.Context(), tenantID)
			ctx = platformmw.WithUserID(ctx, userID)
			ctx = platformmw.WithUserRole(ctx, role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func applyBaseMigrations(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	for _, f := range []string{
		"../../../db/migrations/0001_create_tenants.up.sql",
		"../../../db/migrations/0002_create_auth_tables.up.sql",
		"../../../db/migrations/0003_create_credentials_tables.up.sql",
		"../../../db/migrations/0004_create_device_token_tables.up.sql",
		"../../../db/migrations/0005_create_clients_tables.up.sql",
		"../../../db/migrations/0006_create_vehicles_tables.up.sql",
		"../../../db/migrations/0007_create_drivers_tables.up.sql",
		"../../../db/migrations/0008_create_routes_tables.up.sql",
	} {
		b, err := os.ReadFile(f)
		require.NoError(t, err, f)
		_, err = pool.Exec(ctx, string(b))
		require.NoError(t, err, f)
	}
}

func applyMigration0009(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	b, err := os.ReadFile("../../../db/migrations/0009_create_pickup_points_passengers.up.sql")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, string(b))
	require.NoError(t, err)
}

func applyMigration0024(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	b, err := os.ReadFile("../../../db/migrations/0024_route_proposal_bag_osrm.up.sql")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, string(b))
	require.NoError(t, err)
}

func applyMigration0038(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	b, err := os.ReadFile("../../../db/migrations/0038_motor_contract_vehicle.up.sql")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, string(b))
	require.NoError(t, err)
}

func applyMigration0039(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	b, err := os.ReadFile("../../../db/migrations/0039_passengers_route_id_pickup_lifecycle.up.sql")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, string(b))
	require.NoError(t, err)
}

func seedTenant(t *testing.T, pool *pgxpool.Pool, name, cnpj string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO tenants (id, name, legal_name, document, email, status, timezone)
		 VALUES ($1, $2, $2, $3, $4, 'active', 'America/Sao_Paulo')`,
		id, name, cnpj, fmt.Sprintf("%s@test.com", name),
	)
	require.NoError(t, err)
	_, err = pool.Exec(context.Background(),
		`INSERT INTO tenant_configs (tenant_id) VALUES ($1)`, id)
	require.NoError(t, err)
	return id
}

func seedUser(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1, $2, $3, $4, 'active')`,
		id, tenantID, "U", fmt.Sprintf("u%s@test.com", id.String()[:8]),
	)
	require.NoError(t, err)
	return id
}

func seedClient(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID, doc string, status string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	slug := "c-" + strings.ReplaceAll(doc, " ", "")
	if len(slug) > 50 {
		slug = slug[:50]
	}
	ctx := context.Background()
	_, err := pool.Exec(ctx,
		`INSERT INTO clients (id, tenant_id, name, legal_name, document, slug, address_street, address_number, address_city, address_state, address_zip, lat, lng, phone, status)
		 VALUES ($1,$2,'Cli','Cli',$3,$4,'Rua','100','City','SP','01310100',-23.5,-46.6,'5511972346639',$5)`,
		id, tenantID, doc, slug, status,
	)
	require.NoError(t, err)
	return id
}

func newRouteJSON(name, code string, clientID, vehicleID, driverID any, arrival string) map[string]any {
	return map[string]any{
		"name": name, "code": code,
		"client_id": clientID, "vehicle_id": vehicleID, "driver_id": driverID,
		"arrival_deadline": arrival,
	}
}

func seedVehicle(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID, plate string, cap int, status string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO vehicles (id, tenant_id, license_plate, passenger_capacity, status)
		 VALUES ($1,$2,$3,$4,$5)`,
		id, tenantID, plate, cap, status,
	)
	require.NoError(t, err)
	return id
}

func seedDriver(t *testing.T, pool *pgxpool.Pool, tenantID, userID uuid.UUID, status string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO drivers (id, tenant_id, user_id, name, status) VALUES ($1,$2,$3,'D',$4)`,
		id, tenantID, userID, status,
	)
	require.NoError(t, err)
	return id
}

type routeServerOpts struct {
	role            string
	engine          domain.RoutingEngine
	osrmUnavailable bool
}

func startMockOSRMServer(t *testing.T, unavailable bool) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if unavailable {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		if !strings.Contains(r.URL.Path, "/table/v1/driving/") {
			http.NotFound(w, r)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/table/v1/driving/")
		path = strings.Split(path, "?")[0]
		n := len(strings.Split(path, ";"))
		durs := make([][]float64, n)
		for i := range durs {
			durs[i] = make([]float64, n)
			for j := range durs[i] {
				if i == j {
					durs[i][j] = 0
				} else {
					durs[i][j] = float64(100*(i+1) + j + 1)
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"code": "Ok", "durations": durs})
	}))
}

func setupRouteServer(t *testing.T, opts routeServerOpts) (baseURL string, tenantID, userID uuid.UUID, pool *pgxpool.Pool, cleanup func()) {
	t.Helper()
	require.NotNil(t, sharedPool)
	pool = sharedPool
	if opts.engine == nil {
		opts.engine = routeinfra.HaversineRoutingEngine{}
	}
	osrmSrv := startMockOSRMServer(t, opts.osrmUnavailable)

	tenantID = seedTenant(t, pool, "RtTenant", freshRouteTenantCNPJ())
	userID = seedUser(t, pool, tenantID)

	ctx := context.Background()
	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	require.NoError(t, permCache.Load(ctx))

	repo := routeinfra.NewRepository(pool)
	tenantCfg := routeinfra.NewTenantConfigReader(pool)
	vr := routeinfra.NewVehicleReader(pool)
	dr := routeinfra.NewDriverReader(pool)
	cr := routeinfra.NewClientReader(pool)
	pr := routeinfra.NewPickupPointReader(pool)
	pas := routeinfra.NewPassengerReader(pool)
	detail := routeapp.NewRouteDetailBuilder(tenantCfg, vr, pas, pr)

	routeGenStore := routeinfra.NewRouteGenerationStore(pool)
	osrmClient := routeinfra.NewOSRMTableClient(osrmSrv.URL, osrmSrv.Client())
	routeGenEngine := routeinfra.NewRouteMotorEngine(osrmClient)
	routeContractMotor := routeinfra.NewContractMotorReader(pool)
	routeMotorReader := routeinfra.NewRouteMotorReader(pool)
	routePropBinder := routeinfra.NewProposalPassengerBinder(pool)
	generateRoutesUC := routeapp.NewGenerateRoutesUseCase(
		repo, routeGenStore, routeGenEngine, pas, cr, vr, dr, routeContractMotor, routeMotorReader, routePropBinder,
	)
	assignPassengersUC := routeapp.NewAssignPassengersUseCase(repo, pas, vr, routePropBinder)
	listExecUC := routeapp.NewListRouteGenerationExecutionsUseCase(routeGenStore)
	getExecUC := routeapp.NewGetRouteGenerationExecutionUseCase(routeGenStore, repo)
	regenerateRouteGenUC := routeapp.NewRegenerateRouteGenerationUseCase(generateRoutesUC)
	approveProposalUC := routeapp.NewApproveRouteProposalUseCase(repo, routeGenStore)
	rejectProposalUC := routeapp.NewRejectRouteProposalUseCase(repo, routeGenStore)
	bulkProposalsUC := routeapp.NewBulkRouteProposalsUseCase(approveProposalUC, rejectProposalUC)

	pickupRepo := passengerinfra.NewPickupPointRepository(pool)
	passRR := passengerinfra.NewRouteReader(pool)
	passTenantCfg := passengerinfra.NewTenantConfigReader(pool)
	reorderPickupsUC := passengerapp.NewReorderPickupPointsUseCase(pickupRepo, passRR, passTenantCfg)
	pickupReorderBridge := &routeadapter.PickupReorderBridge{Inner: reorderPickupsUC}
	reorderRouteStopsUC := routeapp.NewReorderRouteStopsUseCase(repo, pickupReorderBridge)

	h := routehandler.New(
		routeapp.NewCreateRouteUseCase(repo, vr, dr, cr),
		routeapp.NewGetRouteUseCase(repo, detail),
		routeapp.NewListRoutesUseCase(repo, pas),
		routeapp.NewUpdateRouteUseCase(repo, vr, dr, cr),
		routeapp.NewPatchRouteUseCase(repo, vr, dr, cr, pas, detail, nil),
		routeapp.NewCalculateGeometryUseCase(repo, pr, cr, tenantCfg, opts.engine, detail),
		routeapp.NewApproveDurationOverrideUseCase(repo, cr, tenantCfg, detail),
		routeapp.NewPublishRouteUseCase(repo, tenantCfg, vr, cr, pas, pr, detail, nil),
		generateRoutesUC,
		assignPassengersUC,
		listExecUC,
		getExecUC,
		regenerateRouteGenUC,
		approveProposalUC,
		rejectProposalUC,
		bulkProposalsUC,
		reorderRouteStopsUC,
		permCache,
	)

	r := chi.NewRouter()
	role := opts.role
	if role == "" {
		role = "tenant_admin"
	}
	r.Use(makeAuthMiddleware(tenantID, userID, role))
	r.Mount("/api/v1/routes", h.Routes())
	r.Mount("/api/v1/route-generation-executions", h.ExecutionRoutes())

	srv := httptest.NewServer(r)
	cleanup = func() {
		srv.Close()
		osrmSrv.Close()
	}
	return srv.URL, tenantID, userID, pool, cleanup
}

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

func decodeErr(t *testing.T, resp *http.Response) (code, msg string) {
	t.Helper()
	var env map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
	er, _ := env["error"].(map[string]any)
	code, _ = er["code"].(string)
	msg, _ = er["message"].(string)
	return code, msg
}

func TestCreateRoute_HappyPath(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()

	cid := seedClient(t, pool, tenantID, "99888777000199", "active")
	vid := seedVehicle(t, pool, tenantID, "RTX9K88", 40, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")

	body := newRouteJSON("Rota A", "RT-HAPPY-01", cid.String(), vid.String(), did.String(), "08:30")
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&wrap))
	m := wrap["data"].(map[string]any)
	assert.Equal(t, "draft", m["status"])
	assert.Equal(t, "inactive", m["operational_status"])
	assert.Equal(t, "RT-HAPPY-01", m["code"])
	assert.Regexp(t, `^R-c-99888777000199-\d{4}$`, m["internal_code"])
}

func TestCreateRoute_VehicleUnavailable(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()

	cid := seedClient(t, pool, tenantID, "88777666000188", "active")
	vid := seedVehicle(t, pool, tenantID, "RTX9K89", 10, "maintenance")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")

	body := newRouteJSON("Rota B", "RT-B-01", cid.String(), vid.String(), did.String(), "09:00")
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	code, _ := decodeErr(t, resp)
	assert.Equal(t, "VEHICLE_UNAVAILABLE", code)
}

func TestCreateRoute_DriverInactive(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()

	cid := seedClient(t, pool, tenantID, "77666555000177", "active")
	vid := seedVehicle(t, pool, tenantID, "RTX9K90", 10, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "inactive")

	body := newRouteJSON("Rota C", "RT-C-01", cid.String(), vid.String(), did.String(), "09:00")
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	code, _ := decodeErr(t, resp)
	assert.Equal(t, "DRIVER_INACTIVE", code)
}

func TestCreateRoute_ClientInactive(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()

	cid := seedClient(t, pool, tenantID, "66555444000166", "inactive")
	vid := seedVehicle(t, pool, tenantID, "RTX9K91", 10, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")

	body := newRouteJSON("Rota D", "RT-D-01", cid.String(), vid.String(), did.String(), "09:00")
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	code, _ := decodeErr(t, resp)
	assert.Equal(t, "CLIENT_INACTIVE", code)
}

func TestCreateRoute_CrossTenantReference(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()

	t2 := seedTenant(t, pool, "Other", validCNPJOther)
	cOther := seedClient(t, pool, t2, "55444333000155", "active")

	vid := seedVehicle(t, pool, tenantID, "RTX9K92", 10, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")

	body := newRouteJSON("Rota X", "RT-X-01", cOther.String(), vid.String(), did.String(), "09:00")
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	code, _ := decodeErr(t, resp)
	assert.Equal(t, "CROSS_TENANT_REFERENCE", code)
}

type failEngine struct{}

func (failEngine) Route(context.Context, []domain.LatLng) (domain.RouteGeometryResult, error) {
	return domain.RouteGeometryResult{}, fmt.Errorf("engine down")
}

func TestCalculateGeometry_EngineUnavailable(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin", engine: failEngine{}})
	defer cleanup()

	cid := seedClient(t, pool, tenantID, "44333222000144", "active")
	vid := seedVehicle(t, pool, tenantID, "RTX9K93", 10, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")

	rb := newRouteJSON("Rota E", "RT-E-01", cid.String(), vid.String(), did.String(), "07:00")
	r1 := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", rb)
	require.Equal(t, http.StatusCreated, r1.StatusCode)
	var r1Env map[string]any
	require.NoError(t, json.NewDecoder(r1.Body).Decode(&r1Env))
	r1.Body.Close()
	created := r1Env["data"].(map[string]any)
	rid := created["id"].(string)

	_, err := pool.Exec(context.Background(),
		`INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng)
		 VALUES ($1,$2,$3,1,'P1',-23.5,-46.6)`,
		uuid.New(), tenantID, rid,
	)
	require.NoError(t, err)

	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/"+rid+"/calculate-geometry", nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
}

func createRoutedFixtures(t *testing.T, baseURL string, pool *pgxpool.Pool, tenantID uuid.UUID) (routeID string, pickupEmpty uuid.UUID, pickupWith uuid.UUID) {
	t.Helper()
	cid := seedClient(t, pool, tenantID, "33222111000133", "active")
	vid := seedVehicle(t, pool, tenantID, "RTX9K94", 2, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	rb := newRouteJSON("Rota F", "RT-FIX-01", cid.String(), vid.String(), did.String(), "18:00")
	r1 := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", rb)
	require.Equal(t, http.StatusCreated, r1.StatusCode)
	var r1Env map[string]any
	require.NoError(t, json.NewDecoder(r1.Body).Decode(&r1Env))
	r1.Body.Close()
	created := r1Env["data"].(map[string]any)
	routeID = created["id"].(string)
	rUUID := uuid.MustParse(routeID)

	p1 := uuid.New()
	p2 := uuid.New()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng) VALUES
		 ($1,$2,$3,1,'Near',-23.5000,-46.6000),
		 ($4,$2,$3,2,'Far',-23.6000,-46.7000)`,
		p1, tenantID, rUUID, p2,
	)
	require.NoError(t, err)

	uPass := seedUser(t, pool, tenantID)
	_, err = pool.Exec(context.Background(),
		`INSERT INTO passengers (id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, residential_street, residential_city, residential_state, status)
		 VALUES ($1,$2,$3,$4,$6,$5,'Pax','Rua','City','SP','active')`,
		uuid.New(), tenantID, uPass, cid, p2, rUUID,
	)
	require.NoError(t, err)

	return routeID, p1, p2
}

func TestPublish_NoGeometry(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()

	rid, _, _ := createRoutedFixtures(t, baseURL, pool, tenantID)
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/"+rid+"/publish", nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	code, _ := decodeErr(t, resp)
	assert.Equal(t, "NO_GEOMETRY", code)
}

func TestPublish_ClientInactive(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()

	rid, _, _ := createRoutedFixtures(t, baseURL, pool, tenantID)
	cg := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/"+rid+"/calculate-geometry", nil)
	require.Equal(t, http.StatusOK, cg.StatusCode)
	cg.Body.Close()

	_, err := pool.Exec(context.Background(),
		`UPDATE clients SET status = 'inactive' WHERE id = (SELECT client_id FROM routes WHERE id = $1::uuid)`,
		rid,
	)
	require.NoError(t, err)

	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/"+rid+"/publish", nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	code, _ := decodeErr(t, resp)
	assert.Equal(t, "CLIENT_INACTIVE", code)
}

func TestPublish_CapacityExceeded(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()

	rid, _, p2 := createRoutedFixtures(t, baseURL, pool, tenantID)

	// Two extra active passengers on same pickup (total 3 > capacity 2)
	for i := 0; i < 2; i++ {
		u := seedUser(t, pool, tenantID)
		rUUID := uuid.MustParse(rid)
		_, err := pool.Exec(context.Background(),
			`INSERT INTO passengers (id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, residential_street, residential_city, residential_state, status)
			 VALUES ($1,$2,$3,(SELECT client_id FROM routes WHERE id = $4),$4,$5,'Px','Rua','City','SP','active')`,
			uuid.New(), tenantID, u, rUUID, p2,
		)
		require.NoError(t, err)
	}

	cg := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/"+rid+"/calculate-geometry", nil)
	require.Equal(t, http.StatusOK, cg.StatusCode)
	cg.Body.Close()

	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/"+rid+"/publish", nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	code, _ := decodeErr(t, resp)
	assert.Equal(t, "CAPACITY_EXCEEDED", code)
}

func TestPublish_DurationThenApprove(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()

	rid, pEmpty, pWith := createRoutedFixtures(t, baseURL, pool, tenantID)
	_ = pEmpty
	_ = pWith

	rUUID := uuid.MustParse(rid)
	_, err := pool.Exec(context.Background(),
		`UPDATE tenant_configs SET max_route_duration_min = 30 WHERE tenant_id = $1`, tenantID)
	require.NoError(t, err)
	// Stretch second leg so Haversine engine exceeds tenant max (RN-08.3).
	_, err = pool.Exec(context.Background(),
		`UPDATE pickup_points SET lat = 48.8584, lng = 2.2945 WHERE tenant_id = $1 AND route_id = $2 AND sequence_order = 2`,
		tenantID, rUUID,
	)
	require.NoError(t, err)

	cg := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/"+rid+"/calculate-geometry", nil)
	require.Equal(t, http.StatusOK, cg.StatusCode)
	cg.Body.Close()

	pub1 := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/"+rid+"/publish", nil)
	require.Equal(t, http.StatusUnprocessableEntity, pub1.StatusCode)
	pub1.Body.Close()

	ap := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/"+rid+"/approve-duration-override", nil)
	require.Equal(t, http.StatusOK, ap.StatusCode)
	ap.Body.Close()

	pub2 := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/"+rid+"/publish", nil)
	defer pub2.Body.Close()
	require.Equal(t, http.StatusOK, pub2.StatusCode)
	var pub2Env map[string]any
	require.NoError(t, json.NewDecoder(pub2.Body).Decode(&pub2Env))
	out := pub2Env["data"].(map[string]any)
	assert.EqualValues(t, 1, out["published_version"])
	assert.NotNil(t, out["last_published_at"])
	assert.NotNil(t, out["parameters_snapshot"])
}

func TestPublish_HappyPath_WarningsEmptyPickup(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()

	rid, _, _ := createRoutedFixtures(t, baseURL, pool, tenantID)
	_, err := pool.Exec(context.Background(),
		`UPDATE tenant_configs SET max_route_duration_min = 480, min_stop_distance_m = 0 WHERE tenant_id = $1`, tenantID)
	require.NoError(t, err)

	cg := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/"+rid+"/calculate-geometry", nil)
	require.Equal(t, http.StatusOK, cg.StatusCode)
	cg.Body.Close()

	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/"+rid+"/publish", nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var respEnv map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&respEnv))
	out := respEnv["data"].(map[string]any)
	w, ok := out["warnings"].([]any)
	require.True(t, ok)
	found := false
	for _, x := range w {
		if s, _ := x.(string); s == "empty_pickup_points" {
			found = true
		}
	}
	assert.True(t, found)
}

func TestArchiveRoute_AffectedPassengers(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()

	rid, _, _ := createRoutedFixtures(t, baseURL, pool, tenantID)
	resp := doJSON(t, http.MethodPatch, baseURL+"/api/v1/routes/"+rid, map[string]any{"status": "archived"})
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var respEnv map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&respEnv))
	out := respEnv["data"].(map[string]any)
	assert.Equal(t, "archived", out["status"])
	c, ok := out["affected_passengers_count"].(float64)
	require.True(t, ok)
	assert.EqualValues(t, 1, int(c))
}

func TestOperations_CannotPublishRoute(t *testing.T) {
	baseURL, _, _, _, cleanup := setupRouteServer(t, routeServerOpts{role: "operations"})
	defer cleanup()
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/"+uuid.New().String()+"/publish", nil)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func TestOperations_CannotCreateRoute(t *testing.T) {
	baseURL, _, _, _, cleanup := setupRouteServer(t, routeServerOpts{role: "operations"})
	defer cleanup()
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("X", "RT-OPS-X",
		uuid.New().String(), uuid.New().String(), uuid.New().String(), "08:00"))
	defer resp.Body.Close()
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func TestCalculateGeometry_Success(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	rid, _, _ := createRoutedFixtures(t, baseURL, pool, tenantID)
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/"+rid+"/calculate-geometry", nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var respEnv map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&respEnv))
	m := respEnv["data"].(map[string]any)
	assert.NotNil(t, m["encoded_polyline"])
	assert.NotNil(t, m["geometry_calculated_at"])
}

func TestCreateRoute_MissingCode_400(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "22111222000155", "active")
	vid := seedVehicle(t, pool, tenantID, "RTX9KAA", 10, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	body := map[string]any{
		"name": "Sem código", "client_id": cid.String(), "vehicle_id": vid.String(), "driver_id": did.String(),
		"arrival_deadline": "10:00",
	}
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	code, _ := decodeErr(t, resp)
	assert.Equal(t, "ROUTE_CODE_REQUIRED", code)
}

func TestCreateRoute_DuplicateCode_409(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "33111333000166", "active")
	vid := seedVehicle(t, pool, tenantID, "RTX9KAB", 10, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	b := newRouteJSON("R1", "RT-DUP", cid.String(), vid.String(), did.String(), "08:00")
	r0 := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", b)
	require.Equal(t, http.StatusCreated, r0.StatusCode)
	r0.Body.Close()
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("R2", "RT-DUP", cid.String(), vid.String(), did.String(), "09:00"))
	defer resp.Body.Close()
	require.Equal(t, http.StatusConflict, resp.StatusCode)
	code, _ := decodeErr(t, resp)
	assert.Equal(t, "DUPLICATE_ROUTE_CODE", code)
}

func TestCreateRoute_InternalCodeSequence(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "44111444000177", "active")
	vid := seedVehicle(t, pool, tenantID, "RTX9KAC", 10, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	var codes []string
	for i, c := range []string{"RT-SEQ-01", "RT-SEQ-02", "RT-SEQ-03"} {
		resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON(fmt.Sprintf("R%d", i), c, cid.String(), vid.String(), did.String(), "07:30"))
		require.Equal(t, http.StatusCreated, resp.StatusCode)
		var env map[string]any
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
		resp.Body.Close()
		ic := env["data"].(map[string]any)["internal_code"].(string)
		codes = append(codes, ic)
	}
	assert.Equal(t, "R-c-44111444000177-0001", codes[0])
	assert.Equal(t, "R-c-44111444000177-0002", codes[1])
	assert.Equal(t, "R-c-44111444000177-0003", codes[2])
}

func TestPut_BodyOperationalStatus_Readonly422(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "55111555000188", "active")
	vid := seedVehicle(t, pool, tenantID, "RTX9KAD", 10, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("R", "RT-PUT-1", cid.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	var env map[string]any
	require.NoError(t, json.NewDecoder(cr.Body).Decode(&env))
	cr.Body.Close()
	rid := env["data"].(map[string]any)["id"].(string)
	active := "active"
	putBody := newRouteJSON("R2", "RT-PUT-2", cid.String(), vid.String(), did.String(), "09:00")
	putBody["operational_status"] = active
	resp := doJSON(t, http.MethodPut, baseURL+"/api/v1/routes/"+rid, putBody)
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	code, _ := decodeErr(t, resp)
	assert.Equal(t, "OPERATIONAL_STATUS_READONLY", code)
}

func TestAdapter_SetOperationalStatus_Active(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "66111666000199", "active")
	vid := seedVehicle(t, pool, tenantID, "RTX9KAE", 10, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("R", "RT-AD-1", cid.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	var env map[string]any
	require.NoError(t, json.NewDecoder(cr.Body).Decode(&env))
	cr.Body.Close()
	rid := uuid.MustParse(env["data"].(map[string]any)["id"].(string))

	repo := routeinfra.NewRepository(pool)
	ad := routeadapter.NewOperationalStatusAdapter(routeapp.NewMarkRouteOperationalStatusUseCase(repo))
	require.NoError(t, ad.SetOperationalStatus(context.Background(), tenantID, rid, clientdomain.RouteOperationalStatusActive))

	get := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes/"+rid.String(), nil)
	defer get.Body.Close()
	require.Equal(t, http.StatusOK, get.StatusCode)
	var g map[string]any
	require.NoError(t, json.NewDecoder(get.Body).Decode(&g))
	data := g["data"].(map[string]any)
	assert.Equal(t, "active", data["operational_status"])
}

func TestFinalizeWorker_InactivePendingToInactive(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "77111777000100", "active")
	vid := seedVehicle(t, pool, tenantID, "RTX9KAF", 10, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("R", "RT-WK-1", cid.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	var env map[string]any
	require.NoError(t, json.NewDecoder(cr.Body).Decode(&env))
	cr.Body.Close()
	rid := uuid.MustParse(env["data"].(map[string]any)["id"].(string))

	repo := routeinfra.NewRepository(pool)
	mark := routeapp.NewMarkRouteOperationalStatusUseCase(repo)
	ad := routeadapter.NewOperationalStatusAdapter(mark)
	require.NoError(t, ad.SetOperationalStatus(context.Background(), tenantID, rid, clientdomain.RouteOperationalStatusActive))
	require.NoError(t, ad.SetOperationalStatus(context.Background(), tenantID, rid, clientdomain.RouteOperationalStatusInactivePending))

	exec := routeinfra.NewRouteExecutionReader(pool)
	w := routeapp.NewFinalizeRouteDeactivationWorker(repo, exec, mark)
	w.RunOnce(context.Background(), nil)

	get := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes/"+rid.String(), nil)
	defer get.Body.Close()
	require.Equal(t, http.StatusOK, get.StatusCode)
	var g map[string]any
	require.NoError(t, json.NewDecoder(get.Body).Decode(&g))
	assert.Equal(t, "inactive", g["data"].(map[string]any)["operational_status"])
}

func TestRouteGeneration_NoPassengersSelected(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "88111777000101", "active")
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", map[string]any{
		"client_id":     cid.String(),
		"mode":          "create",
		"passenger_ids": []string{},
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestRouteGeneration_Create_WithGeocodedPassenger(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "89111777000102", "active")
	vid := seedVehicle(t, pool, tenantID, "MOT8K01", 50, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	_ = vid
	_ = did
	pid := seedMotorBagPassenger(t, pool, tenantID, cid)
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Tpl", "RT-TPL-1", cid.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	cr.Body.Close()

	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", map[string]any{
		"client_id":     cid.String(),
		"mode":          "create",
		"passenger_ids": []string{pid.String()},
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
}

func TestRouteGeneration_Redistribute_NoRoutes(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "90111777000103", "active")
	pid := seedMotorBagPassenger(t, pool, tenantID, cid)
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", map[string]any{
		"client_id":     cid.String(),
		"mode":          "redistribute",
		"passenger_ids": []string{pid.String()},
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
}

func TestRouteGeneration_RegenerateEndpoint_Deprecated(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "91111777000104", "active")
	execID := uuid.New()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO route_generation_executions (id, tenant_id, client_id, created_by, status)
		VALUES ($1,$2,$3,$4,'pending')`,
		execID, tenantID, cid, seedUser(t, pool, tenantID))
	require.NoError(t, err)
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/route-generation-executions/"+execID.String()+"/regenerate", nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusGone, resp.StatusCode)
	code, _ := decodeErr(t, resp)
	assert.Equal(t, "ENDPOINT_DEPRECATED", code)
}

func TestRejectProposal_ReturnsPassengersToBag(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "92111777000105", "active")
	vid := seedVehicle(t, pool, tenantID, "MOT8K02", 50, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	pid := seedMotorBagPassenger(t, pool, tenantID, cid)
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Tpl", "RT-TPL-2", cid.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	cr.Body.Close()

	gen := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", map[string]any{
		"client_id":     cid.String(),
		"mode":          "create",
		"passenger_ids": []string{pid.String()},
	})
	require.Equal(t, http.StatusCreated, gen.StatusCode)
	gen.Body.Close()

	var pickupBefore *uuid.UUID
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT pickup_point_id FROM passengers WHERE id = $1`, pid).Scan(&pickupBefore))
	require.NotNil(t, pickupBefore)

	list := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes?client_id="+cid.String(), nil)
	defer list.Body.Close()
	require.Equal(t, http.StatusOK, list.StatusCode)
	var listEnv map[string]any
	require.NoError(t, json.NewDecoder(list.Body).Decode(&listEnv))
	items, _ := listEnv["data"].([]any)
	require.NotEmpty(t, items)
	rid := items[0].(map[string]any)["id"].(string)

	rej := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/"+rid+"/reject-proposal", nil)
	defer rej.Body.Close()
	require.Equal(t, http.StatusNoContent, rej.StatusCode)

	var pickupAfter *uuid.UUID
	var routeAfter *uuid.UUID
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT pickup_point_id, route_id FROM passengers WHERE id = $1`, pid).Scan(&pickupAfter, &routeAfter))
	assert.Nil(t, pickupAfter)
	assert.Nil(t, routeAfter)
}

func seedMotorBagPassenger(t *testing.T, pool *pgxpool.Pool, tenantID, clientID uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	uid := seedUser(t, pool, tenantID)
	_, err := pool.Exec(context.Background(), `
		INSERT INTO passengers (
			id, tenant_id, user_id, client_id, name, residential_street, residential_city, residential_state,
			residential_lat, residential_lng, geocode_quality, status
		) VALUES ($1,$2,$3,$4,'Motor Pax','Rua A','São Paulo','SP',-23.55,-46.63,'ok','active')`,
		id, tenantID, uid, clientID)
	require.NoError(t, err)
	return id
}
