//go:build integration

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
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"

	identityinfra "github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
	passengerapp "github.com/FlavioVilaca/tracking/internal/passenger/application"
	passengerdomain "github.com/FlavioVilaca/tracking/internal/passenger/domain"
	passengerhandler "github.com/FlavioVilaca/tracking/internal/passenger/handler"
	passengerinfra "github.com/FlavioVilaca/tracking/internal/passenger/infrastructure"
	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
	routeadapter "github.com/FlavioVilaca/tracking/internal/route/adapter"
	routeapp "github.com/FlavioVilaca/tracking/internal/route/application"
	routehandler "github.com/FlavioVilaca/tracking/internal/route/handler"
	routeinfra "github.com/FlavioVilaca/tracking/internal/route/infrastructure"
	platformintegrationtest "github.com/FlavioVilaca/tracking/internal/platform/integrationtest"
)

var (
	sharedPool        *pgxpool.Pool
	sharedPermCache   *identityinfra.InMemoryPermissionCache
	sharedContainer   testcontainers.Container
	tenantCNPJCounter int64
	clientDocCounter  int64
	plateCounter      int32
)

var passengerMigrations = []string{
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
	"../../../db/migrations/0025_create_route_execution_tables.up.sql",
	"../../../db/migrations/0039_passengers_route_id_pickup_lifecycle.up.sql",
}

func TestMain(m *testing.M) {
	ctx := context.Background()

	pool, container, err := platformintegrationtest.StartPostgresContainer(ctx)
	if err != nil {
		log.Printf("skipping passenger handler integration tests: %v", err)
		os.Exit(0)
	}
	sharedContainer = container

	if err := platformintegrationtest.ApplyMigrations(ctx, pool, passengerMigrations); err != nil {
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

func freshTenantCNPJ() string {
	n := atomic.AddInt64(&tenantCNPJCounter, 1)
	return fmt.Sprintf("99%012d", n)
}

func freshClientCNPJ() string {
	n := atomic.AddInt64(&clientDocCounter, 1)
	return fmt.Sprintf("88%012d", n)
}

func freshPlate() string {
	n := atomic.AddInt32(&plateCounter, 1)
	return fmt.Sprintf("PAX%04d", n%10000)
}

type integrationStubGeocoder struct{}

func (integrationStubGeocoder) Geocode(_ context.Context, q passengerdomain.AddressQuery) (passengerdomain.GeocodeResult, error) {
	if strings.Contains(strings.ToLower(q.Address), "invalid") {
		return passengerdomain.GeocodeResult{}, &passengerdomain.AddressNotFoundError{Query: q.Address}
	}
	return passengerdomain.GeocodeResult{Lat: -3.119, Lng: -60.021, FormattedAddress: "Rua Teste, Manaus"}, nil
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

func seedTenantWithDocument(t *testing.T, pool *pgxpool.Pool, document string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO tenants (id, name, legal_name, document, email, status, timezone)
		 VALUES ($1,$2,$2,$3,$4,'active','America/Sao_Paulo')`,
		id, "T", document, fmt.Sprintf("t%s@test.com", id.String()[:8]),
	)
	require.NoError(t, err)
	_, err = pool.Exec(context.Background(), `INSERT INTO tenant_configs (tenant_id, min_stop_distance_m) VALUES ($1, 200)`, id)
	require.NoError(t, err)
	return id
}

func seedTenant(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	return seedTenantWithDocument(t, pool, freshTenantCNPJ())
}

func seedUser(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,'U',$3,'active')`,
		id, tenantID, fmt.Sprintf("u%s@test.com", id.String()[:8]),
	)
	require.NoError(t, err)
	return id
}

func seedClient(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID, doc string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	slug := "c-" + strings.ReplaceAll(doc, " ", "")
	if len(slug) > 50 {
		slug = slug[:50]
	}
	ctx := context.Background()
	_, err := pool.Exec(ctx,
		`INSERT INTO clients (id, tenant_id, name, legal_name, document, slug, address_street, address_number, address_city, address_state, address_zip, lat, lng, phone, status)
		 VALUES ($1,$2,'C','C',$3,$4,'Rua','100','City','SP','01310100',-23.5,-46.6,'5511972346639','active')`,
		id, tenantID, doc, slug,
	)
	require.NoError(t, err)
	return id
}

func seedVehicle(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID, plate string, cap int) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO vehicles (id, tenant_id, license_plate, passenger_capacity, status) VALUES ($1,$2,$3,$4,'active')`,
		id, tenantID, plate, cap,
	)
	require.NoError(t, err)
	return id
}

func seedDriver(t *testing.T, pool *pgxpool.Pool, tenantID, userID uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO drivers (id, tenant_id, user_id, name, status) VALUES ($1,$2,$3,'D','active')`,
		id, tenantID, userID,
	)
	require.NoError(t, err)
	return id
}

func wirePassengerAndRouteHandlers(t *testing.T, pool *pgxpool.Pool, permCache platformmw.PermissionCache, roadSnapper passengerdomain.RoadSnapper) (
	*routehandler.RouteHandler,
	*passengerhandler.PassengerHandler,
) {
	t.Helper()
	repo := routeinfra.NewRepository(pool)
	tenantCfg := routeinfra.NewTenantConfigReader(pool)
	vr := routeinfra.NewVehicleReader(pool)
	dr := routeinfra.NewDriverReader(pool)
	cr := routeinfra.NewClientReader(pool)
	pr := routeinfra.NewPickupPointReader(pool)
	pas := routeinfra.NewPassengerReader(pool)
	detail := routeapp.NewRouteDetailBuilder(tenantCfg, vr, pas, pr)

	routeGenStore := routeinfra.NewRouteGenerationStore(pool)
	routeGenEngine := routeinfra.StubRouteGenerationEngine{}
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

	passengerRepo := passengerinfra.NewPassengerRepository(pool)
	pickupRepo := passengerinfra.NewPickupPointRepository(pool)
	passRR := passengerinfra.NewRouteReader(pool)
	passTenantCfg := passengerinfra.NewTenantConfigReader(pool)
	reorderPickupsUC := passengerapp.NewReorderPickupPointsUseCase(pickupRepo, passRR, passTenantCfg)
	pickupReorderBridge := &routeadapter.PickupReorderBridge{Inner: reorderPickupsUC}
	reorderRouteStopsUC := routeapp.NewReorderRouteStopsUseCase(repo, pickupReorderBridge)

	routeH := routehandler.New(
		routeapp.NewCreateRouteUseCase(repo, vr, dr, cr),
		routeapp.NewGetRouteUseCase(repo, detail),
		routeapp.NewListRoutesUseCase(repo, pas),
		routeapp.NewUpdateRouteUseCase(repo, vr, dr, cr),
		routeapp.NewPatchRouteUseCase(repo, vr, dr, cr, pas, detail, nil),
		routeapp.NewCalculateGeometryUseCase(repo, pr, cr, tenantCfg, routeinfra.HaversineRoutingEngine{}, detail),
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

	vread := passengerinfra.NewVehicleReader(pool)
	act := passengerinfra.NewActivationPendingReader(pool)
	passengerTx := passengerinfra.NewPassengerTxRepository(pool)
	passRouteApr := passengerinfra.NewRouteApprovalMarker(pool)
	passengerRouteTx := passengerinfra.NewPassengerRouteTx(pool)
	movePassRouteUC := passengerapp.NewMovePassengerToRouteUseCase(passengerRepo, pickupRepo, passRR, vread, passRouteApr, passengerRouteTx)
	createPassengerUC := passengerapp.NewCreatePassengerUseCase(passengerRepo, pickupRepo, passRR, vread, passengerTx)

	passengerH := passengerhandler.New(
		createPassengerUC,
		passengerapp.NewListPassengersUseCase(passengerRepo),
		passengerapp.NewGetPassengerUseCase(passengerRepo, act),
		passengerapp.NewUpdatePassengerUseCase(passengerRepo),
		passengerapp.NewPatchPassengerStatusUseCase(passengerRepo, passengerTx),
		passengerapp.NewMovePickupPointUseCase(passengerRepo, pickupRepo, passRR, vread, passengerRouteTx),
		movePassRouteUC,
		passengerapp.NewRegenerateActivationUseCase(passengerRepo, passengerTx),
		passengerapp.NewGetPassengerRouteStatusUseCase(
			passengerRepo, pickupRepo,
			passengerinfra.NewPassengerRouteExecutionReader(pool),
			passengerinfra.NullVehiclePositionReader{},
		),
		passengerapp.NewListPickupPointsByRouteUseCase(pickupRepo, passRR),
		passengerapp.NewGetPickupPointUseCase(pickupRepo, passRR),
		passengerapp.NewCreatePickupPointUseCase(pickupRepo, passRR, passTenantCfg, passengerRouteTx),
		passengerapp.NewUpdatePickupPointUseCase(pickupRepo, passRR, passTenantCfg),
		passengerapp.NewDeletePickupPointUseCase(pickupRepo, passengerRepo, passRR),
		reorderPickupsUC,
		passengerapp.NewSnapPickupPointUseCase(roadSnapper, pickupRepo, passRR, passTenantCfg),
		passengerapp.NewGeocodePickupAddressUseCase(integrationStubGeocoder{}),
		permCache,
	)
	return routeH, passengerH
}

type testServer struct {
	URL      string
	TenantID uuid.UUID
	AdminUID uuid.UUID
	Pool     *pgxpool.Pool
	Cleanup  func()
}

func setupPassengerTestServer(t *testing.T, role string) testServer {
	return setupPassengerTestServerWithSnapper(t, role, nil)
}

func setupPassengerTestServerWithSnapper(t *testing.T, role string, roadSnapper passengerdomain.RoadSnapper) testServer {
	t.Helper()
	if sharedPool == nil {
		t.Skip("postgres container not available (TestMain skipped)")
	}
	pool := sharedPool
	tenantID := seedTenant(t, pool)
	adminUID := seedUser(t, pool, tenantID)

	if roadSnapper == nil {
		roadSnapper = passengerinfra.NewOSRMRoadSnapper(os.Getenv("OSRM_BASE_URL"), nil)
	}
	routeH, passengerH := wirePassengerAndRouteHandlers(t, pool, sharedPermCache, roadSnapper)

	routesAPI := chi.NewRouter()
	routesAPI.Mount("/", routeH.Routes())
	passengerH.MountPickupRoutes(routesAPI)

	r := chi.NewRouter()
	if role == "" {
		role = "tenant_admin"
	}
	r.Use(makeAuthMiddleware(tenantID, adminUID, role))
	r.Mount("/api/v1/routes", routesAPI)
	r.Mount("/api/v1/passengers", passengerH.PassengerRoutes())
	r.Mount("/api/v1/pickup-points", passengerH.PickupPointSnapRoutes())

	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return testServer{URL: srv.URL, TenantID: tenantID, AdminUID: adminUID, Pool: pool, Cleanup: srv.Close}
}

func newMockOSRMSnapServer(t *testing.T, snapLng, snapLat, distanceM float64) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(w).Encode(map[string]any{
			"code": "Ok",
			"waypoints": []map[string]any{{
				"location": []float64{snapLng, snapLat},
				"distance": distanceM,
			}},
		}))
	}))
}

func TestSnapPickupPoint_OK(t *testing.T) {
	mock := newMockOSRMSnapServer(t, -60.021, -3.119, 3.5)
	defer mock.Close()
	ts := setupPassengerTestServerWithSnapper(t, "tenant_admin", passengerinfra.NewOSRMRoadSnapper(mock.URL, mock.Client()))
	defer ts.Cleanup()
	rid, _, _ := createRouteWithPickup(t, ts)

	body := map[string]any{"lat": -3.12, "lng": -60.02, "route_id": rid.String()}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/pickup-points/snap", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&wrap))
	data, _ := wrap["data"].(map[string]any)
	assert.InDelta(t, -3.119, data["lat"], 1e-6)
	assert.InDelta(t, -60.021, data["lng"], 1e-6)
	assert.InDelta(t, 3.5, data["distance_m"], 1e-6)
}

func TestSnapPickupPoint_NoRoadInRadius(t *testing.T) {
	mock := newMockOSRMSnapServer(t, -60.021, -3.119, 120)
	defer mock.Close()
	ts := setupPassengerTestServerWithSnapper(t, "tenant_admin", passengerinfra.NewOSRMRoadSnapper(mock.URL, mock.Client()))
	defer ts.Cleanup()

	body := map[string]any{"lat": -3.12, "lng": -60.02}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/pickup-points/snap", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&wrap))
	errObj, _ := wrap["error"].(map[string]any)
	assert.Equal(t, "PICKUP_POINT_NO_ROAD_IN_RADIUS", errObj["code"])
}

func TestGeocodePickupAddress_OK(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()

	body := map[string]any{"address": "Rua das Flores, 120, Centro", "city": "Manaus", "state": "AM"}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/pickup-points/geocode", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestGeocodePickupAddress_NotFound(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()

	body := map[string]any{"address": "invalid address xyz"}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/pickup-points/geocode", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&wrap))
	errObj, _ := wrap["error"].(map[string]any)
	assert.Equal(t, "ADDRESS_NOT_FOUND", errObj["code"])
}

func createRouteWithPickupForTenant(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID) (routeID, pickupID, clientID uuid.UUID) {
	t.Helper()
	clientID = seedClient(t, pool, tenantID, freshClientCNPJ())
	uid := seedUser(t, pool, tenantID)
	vid := seedVehicle(t, pool, tenantID, freshPlate(), 5)
	did := seedDriver(t, pool, tenantID, uid)

	routeID = uuid.New()
	ic := fmt.Sprintf("R-seed-%s", strings.ReplaceAll(routeID.String(), "-", ""))
	rc := fmt.Sprintf("RT-%s", routeID.String()[:8])
	_, err := pool.Exec(context.Background(),
		`INSERT INTO routes (id, tenant_id, client_id, vehicle_id, driver_id, internal_code, code, name, arrival_deadline, status, operational_status)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,'R1','08:00:00','draft','inactive')`,
		routeID, tenantID, clientID, vid, did, ic, rc,
	)
	require.NoError(t, err)

	pickupID = uuid.New()
	_, err = pool.Exec(context.Background(),
		`INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng)
		 VALUES ($1,$2,$3,1,'P1',-23.5000,-46.6000)`,
		pickupID, tenantID, routeID,
	)
	require.NoError(t, err)
	return routeID, pickupID, clientID
}

func createRouteWithPickup(t *testing.T, ts testServer) (routeID, pickupID, clientID uuid.UUID) {
	return createRouteWithPickupForTenant(t, ts.Pool, ts.TenantID)
}

func TestCreatePassenger_HappyPath(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()

	rid, pid, cid := createRouteWithPickup(t, ts)

	reqBody := map[string]any{
		"name": "João", "client_id": cid.String(), "pickup_point_id": pid.String(),
		"residential_street": "Rua A", "residential_city": "City", "residential_state": "SP",
		"residential_lat": -23.51, "residential_lng": -46.61,
	}
	raw, _ := json.Marshal(reqBody)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/passengers", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&wrap))
	created := wrap["data"].(map[string]any)
	assert.NotEmpty(t, created["activation_code"])
	pass := created["passenger"].(map[string]any)
	assert.Equal(t, "João", pass["name"])
	_ = rid
}

func TestCreatePassenger_ClientMismatch(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()

	rid, pid, _ := createRouteWithPickup(t, ts)
	otherClient := seedClient(t, ts.Pool, ts.TenantID, freshClientCNPJ())
	_ = rid

	reqBody := map[string]any{
		"name": "X", "client_id": otherClient.String(), "pickup_point_id": pid.String(),
		"residential_street": "Rua", "residential_city": "C", "residential_state": "RJ",
	}
	raw, _ := json.Marshal(reqBody)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/passengers", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
}

func TestGetPassenger_NotFound(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/passengers/"+uuid.NewString(), nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestPassengerRole_ForbiddenOnOfficeEndpoints(t *testing.T) {
	ts := setupPassengerTestServer(t, "passenger")
	defer ts.Cleanup()

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/passengers", nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func TestFinance_ForbiddenCreatePassenger(t *testing.T) {
	ts := setupPassengerTestServer(t, "finance")
	defer ts.Cleanup()

	_, pid, cid := createRouteWithPickup(t, ts)
	body := map[string]any{
		"name": "X", "client_id": cid.String(), "pickup_point_id": pid.String(),
		"residential_street": "R", "residential_city": "C", "residential_state": "SP",
	}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/passengers", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func TestPickupOutsideRouteArea_CreatePoint(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	rid, _, cid := createRouteWithPickup(t, ts)
	passID := createPassengerOnRouteOnly(t, ts.URL, rid, cid, "SemParada")

	body := map[string]any{
		"reference_name": "Paris", "lat": 48.8584, "lng": 2.2945,
		"passenger_ids": []string{passID.String()},
	}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/routes/"+rid.String()+"/pickup-points", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&wrap))
	errObj, _ := wrap["error"].(map[string]any)
	assert.Equal(t, "PICKUP_OUTSIDE_ROUTE_AREA", errObj["code"])
}

func TestPickupTooClose_CreateSecondPoint(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	rid, _, cid := createRouteWithPickup(t, ts)
	passID := createPassengerOnRouteOnly(t, ts.URL, rid, cid, "SemParada2")

	// Second point < 200 m from first (-23.5000,-46.6000)
	body := map[string]any{
		"reference_name": "P2", "lat": -23.5005, "lng": -46.6005,
		"passenger_ids": []string{passID.String()},
	}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/routes/"+rid.String()+"/pickup-points", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
}

// ── C4 cross-tenant isolation (RN-01.9 / SKILL 07) ───────────────────────────

type crossTenantHarness struct {
	Srv     *httptest.Server
	TenantA uuid.UUID
	TenantB uuid.UUID
	Pool    *pgxpool.Pool
	Cleanup func()
}

func (h crossTenantHarness) baseA() string { return h.Srv.URL + "/ta" }
func (h crossTenantHarness) baseB() string { return h.Srv.URL + "/tb" }

func setupCrossTenantPassengerHarness(t *testing.T) crossTenantHarness {
	t.Helper()
	if sharedPool == nil {
		t.Skip("postgres container not available (TestMain skipped)")
	}
	pool := sharedPool
	ta := seedTenantWithDocument(t, pool, freshTenantCNPJ())
	tb := seedTenantWithDocument(t, pool, freshTenantCNPJ())
	adminA := seedUser(t, pool, ta)
	adminB := seedUser(t, pool, tb)

	osrmSnap := passengerinfra.NewOSRMRoadSnapper(os.Getenv("OSRM_BASE_URL"), nil)
	routeH, passengerH := wirePassengerAndRouteHandlers(t, pool, sharedPermCache, osrmSnap)

	root := chi.NewRouter()
	mountBranch := func(prefix string, tid, uid uuid.UUID) {
		root.Route("/"+prefix, func(rt chi.Router) {
			rt.Use(makeAuthMiddleware(tid, uid, "tenant_admin"))
			sub := chi.NewRouter()
			sub.Mount("/", routeH.Routes())
			passengerH.MountPickupRoutes(sub)
			rt.Mount("/api/v1/routes", sub)
			rt.Mount("/api/v1/passengers", passengerH.PassengerRoutes())
			rt.Mount("/api/v1/pickup-points", passengerH.PickupPointSnapRoutes())
		})
	}
	mountBranch("ta", ta, adminA)
	mountBranch("tb", tb, adminB)

	srv := httptest.NewServer(root)
	t.Cleanup(srv.Close)
	return crossTenantHarness{Srv: srv, TenantA: ta, TenantB: tb, Pool: pool, Cleanup: srv.Close}
}

func createPassengerOnRouteOnly(t *testing.T, baseURL string, rid, cid uuid.UUID, name string) uuid.UUID {
	t.Helper()
	reqBody := map[string]any{
		"name": name, "client_id": cid.String(), "route_id": rid.String(),
		"residential_street": "Rua A", "residential_city": "City", "residential_state": "SP",
		"residential_lat": -23.51, "residential_lng": -46.61,
	}
	raw, err := json.Marshal(reqBody)
	require.NoError(t, err)
	req, err := http.NewRequest(http.MethodPost, baseURL+"/api/v1/passengers", bytes.NewReader(raw))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&wrap))
	data := wrap["data"].(map[string]any)
	pass := data["passenger"].(map[string]any)
	idStr := pass["id"].(string)
	return uuid.MustParse(idStr)
}

func createPassengerOn(t *testing.T, baseURL string, _ /* routeID */, pid, cid uuid.UUID, name string) uuid.UUID {
	t.Helper()
	reqBody := map[string]any{
		"name": name, "client_id": cid.String(), "pickup_point_id": pid.String(),
		"residential_street": "Rua A", "residential_city": "City", "residential_state": "SP",
		"residential_lat": -23.51, "residential_lng": -46.61,
	}
	raw, err := json.Marshal(reqBody)
	require.NoError(t, err)
	req, err := http.NewRequest(http.MethodPost, baseURL+"/api/v1/passengers", bytes.NewReader(raw))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&wrap))
	data := wrap["data"].(map[string]any)
	pass := data["passenger"].(map[string]any)
	idStr := pass["id"].(string)
	return uuid.MustParse(idStr)
}

func TestPassenger_CrossTenantGetReturns404(t *testing.T) {
	h := setupCrossTenantPassengerHarness(t)
	defer h.Cleanup()

	rid, pid, cid := createRouteWithPickupForTenant(t, h.Pool, h.TenantA)
	passID := createPassengerOn(t, h.baseA(), rid, pid, cid, "CrossGET")

	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/v1/passengers/%s", h.baseB(), passID), nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestPassenger_CrossTenantListNotVisible(t *testing.T) {
	h := setupCrossTenantPassengerHarness(t)
	defer h.Cleanup()

	rid, pid, cid := createRouteWithPickupForTenant(t, h.Pool, h.TenantA)
	passID := createPassengerOn(t, h.baseA(), rid, pid, cid, "CrossList")

	req, err := http.NewRequest(http.MethodGet, h.baseB()+"/api/v1/passengers?page=1&per_page=50", nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var env map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
	items, ok := env["data"].([]any)
	require.True(t, ok)
	for _, it := range items {
		row := it.(map[string]any)
		if row["id"].(string) == passID.String() {
			t.Fatalf("passenger from tenant A leaked into tenant B list")
		}
	}
}

func TestPassenger_CrossTenantMutationsReturn404(t *testing.T) {
	h := setupCrossTenantPassengerHarness(t)
	defer h.Cleanup()

	rid, pid, cid := createRouteWithPickupForTenant(t, h.Pool, h.TenantA)
	passID := createPassengerOn(t, h.baseA(), rid, pid, cid, "CrossMut")

	b := h.baseB() + "/api/v1/passengers/" + passID.String()

	t.Run("put", func(t *testing.T) {
		nm := "Nope"
		body, _ := json.Marshal(map[string]any{"name": &nm})
		req, _ := http.NewRequest(http.MethodPut, b, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		resp.Body.Close()
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
	t.Run("regenerate_activation", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodPost, b+"/regenerate-activation", http.NoBody)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		resp.Body.Close()
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

func TestPickupPoint_CrossTenantNotAccessible(t *testing.T) {
	h := setupCrossTenantPassengerHarness(t)
	defer h.Cleanup()

	rid, ppid, _ := createRouteWithPickupForTenant(t, h.Pool, h.TenantA)
	base := fmt.Sprintf("%s/api/v1/routes/%s/pickup-points/%s", h.baseB(), rid, ppid)

	t.Run("get", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodGet, base, nil)
		require.NoError(t, err)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		resp.Body.Close()
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
	t.Run("put", func(t *testing.T) {
		body, _ := json.Marshal(map[string]any{"reference_name": "X"})
		req, err := http.NewRequest(http.MethodPut, base, bytes.NewReader(body))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		resp.Body.Close()
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
	t.Run("delete", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodDelete, base, nil)
		require.NoError(t, err)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		resp.Body.Close()
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

// ── D1 — RBAC viewer / operations (07.3, RN-02.8, docs/modulos/07-gestao-passageiros/modulo-passageiros.md §3) ──

type passengerMultiRoleHarness struct {
	Srv      *httptest.Server
	Admin    string // e.g. {Srv.URL}/admin
	Viewer   string
	Ops      string
	TenantID uuid.UUID
	Pool     *pgxpool.Pool
	Cleanup  func()
}

func setupPassengerMultiRoleHarness(t *testing.T) passengerMultiRoleHarness {
	t.Helper()
	if sharedPool == nil {
		t.Skip("postgres container not available (TestMain skipped)")
	}
	pool := sharedPool
	tenantID := seedTenant(t, pool)
	adminUID := seedUser(t, pool, tenantID)
	viewerUID := seedUser(t, pool, tenantID)
	opsUID := seedUser(t, pool, tenantID)

	osrmSnap := passengerinfra.NewOSRMRoadSnapper(os.Getenv("OSRM_BASE_URL"), nil)
	routeH, passengerH := wirePassengerAndRouteHandlers(t, pool, sharedPermCache, osrmSnap)

	root := chi.NewRouter()
	mount := func(prefix string, uid uuid.UUID, role string) {
		root.Route("/"+prefix, func(rt chi.Router) {
			rt.Use(makeAuthMiddleware(tenantID, uid, role))
			routesAPI := chi.NewRouter()
			routesAPI.Mount("/", routeH.Routes())
			passengerH.MountPickupRoutes(routesAPI)
			rt.Mount("/api/v1/routes", routesAPI)
			rt.Mount("/api/v1/passengers", passengerH.PassengerRoutes())
			rt.Mount("/api/v1/pickup-points", passengerH.PickupPointSnapRoutes())
		})
	}
	mount("admin", adminUID, "tenant_admin")
	mount("viewer", viewerUID, "viewer")
	mount("ops", opsUID, "operations")

	srv := httptest.NewServer(root)
	t.Cleanup(srv.Close)
	return passengerMultiRoleHarness{
		Srv:      srv,
		Admin:    srv.URL + "/admin",
		Viewer:   srv.URL + "/viewer",
		Ops:      srv.URL + "/ops",
		TenantID: tenantID,
		Pool:     pool,
		Cleanup:  srv.Close,
	}
}

func require403ForbiddenEnvelope(t *testing.T, resp *http.Response) {
	t.Helper()
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
	var m map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&m))
	errObj, ok := m["error"].(map[string]any)
	require.True(t, ok, "expected error envelope")
	require.Equal(t, "FORBIDDEN", errObj["code"])
}

type rbacPassengerSeed struct {
	PassengerID uuid.UUID
	RouteID     uuid.UUID
	PickupID    uuid.UUID
	ClientID    uuid.UUID
}

func seedPassengerViaAdminBranch(t *testing.T, adminBase string, pool *pgxpool.Pool, tenantID uuid.UUID) rbacPassengerSeed {
	t.Helper()
	rid, pid, cid := createRouteWithPickupForTenant(t, pool, tenantID)
	reqBody := map[string]any{
		"name": "RBAC Seed", "client_id": cid.String(), "pickup_point_id": pid.String(),
		"residential_street": "Rua", "residential_city": "Cidade", "residential_state": "SP",
		"residential_lat": -23.51, "residential_lng": -46.61,
	}
	raw, err := json.Marshal(reqBody)
	require.NoError(t, err)
	req, err := http.NewRequest(http.MethodPost, adminBase+"/api/v1/passengers", bytes.NewReader(raw))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&wrap))
	data := wrap["data"].(map[string]any)
	pass := data["passenger"].(map[string]any)
	passID := uuid.MustParse(pass["id"].(string))
	return rbacPassengerSeed{PassengerID: passID, RouteID: rid, PickupID: pid, ClientID: cid}
}

func TestRBAC_Viewer_PostPassengers(t *testing.T) {
	h := setupPassengerMultiRoleHarness(t)
	defer h.Cleanup()
	body := map[string]any{"name": "X", "client_id": uuid.NewString(), "pickup_point_id": uuid.NewString(),
		"residential_street": "R", "residential_city": "C", "residential_state": "SP"}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, h.Viewer+"/api/v1/passengers", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require403ForbiddenEnvelope(t, resp)
}

func TestRBAC_Viewer_PutPassengersId(t *testing.T) {
	h := setupPassengerMultiRoleHarness(t)
	defer h.Cleanup()
	nm := "No"
	raw, _ := json.Marshal(map[string]any{"name": &nm})
	req, _ := http.NewRequest(http.MethodPut, h.Viewer+"/api/v1/passengers/"+uuid.NewString(), bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require403ForbiddenEnvelope(t, resp)
}

func TestRBAC_Viewer_PatchPassengersStatus(t *testing.T) {
	h := setupPassengerMultiRoleHarness(t)
	defer h.Cleanup()
	raw, _ := json.Marshal(map[string]any{"status": "inactive"})
	req, _ := http.NewRequest(http.MethodPatch, h.Viewer+"/api/v1/passengers/"+uuid.NewString(), bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require403ForbiddenEnvelope(t, resp)
}

func TestRBAC_Viewer_PatchPassengersPickupPoint(t *testing.T) {
	h := setupPassengerMultiRoleHarness(t)
	defer h.Cleanup()
	raw, _ := json.Marshal(map[string]any{"pickup_point_id": uuid.NewString()})
	req, _ := http.NewRequest(http.MethodPatch, h.Viewer+"/api/v1/passengers/"+uuid.NewString()+"/pickup-point", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require403ForbiddenEnvelope(t, resp)
}

func TestRBAC_Viewer_PostPassengersRegenerateActivation(t *testing.T) {
	h := setupPassengerMultiRoleHarness(t)
	defer h.Cleanup()
	req, _ := http.NewRequest(http.MethodPost, h.Viewer+"/api/v1/passengers/"+uuid.NewString()+"/regenerate-activation", http.NoBody)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require403ForbiddenEnvelope(t, resp)
}

func TestRBAC_Viewer_PostRoutesPickupPoints(t *testing.T) {
	h := setupPassengerMultiRoleHarness(t)
	defer h.Cleanup()
	raw, _ := json.Marshal(map[string]any{"reference_name": "P", "lat": -23.5, "lng": -46.6})
	req, _ := http.NewRequest(http.MethodPost, h.Viewer+"/api/v1/routes/"+uuid.NewString()+"/pickup-points", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require403ForbiddenEnvelope(t, resp)
}

func TestRBAC_Viewer_PutRoutesPickupPoints(t *testing.T) {
	h := setupPassengerMultiRoleHarness(t)
	defer h.Cleanup()
	raw, _ := json.Marshal(map[string]any{"reference_name": "X"})
	req, _ := http.NewRequest(http.MethodPut, h.Viewer+"/api/v1/routes/"+uuid.NewString()+"/pickup-points/"+uuid.NewString(), bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require403ForbiddenEnvelope(t, resp)
}

func TestRBAC_Viewer_DeleteRoutesPickupPoints(t *testing.T) {
	h := setupPassengerMultiRoleHarness(t)
	defer h.Cleanup()
	req, _ := http.NewRequest(http.MethodDelete, h.Viewer+"/api/v1/routes/"+uuid.NewString()+"/pickup-points/"+uuid.NewString(), nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require403ForbiddenEnvelope(t, resp)
}

func TestRBAC_Viewer_GetPassengers(t *testing.T) {
	h := setupPassengerMultiRoleHarness(t)
	defer h.Cleanup()
	_ = seedPassengerViaAdminBranch(t, h.Admin, h.Pool, h.TenantID)
	req, _ := http.NewRequest(http.MethodGet, h.Viewer+"/api/v1/passengers?page=1&per_page=50", nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var env map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
	_, ok := env["data"].([]any)
	require.True(t, ok)
}

func TestRBAC_Viewer_GetPassengersId(t *testing.T) {
	h := setupPassengerMultiRoleHarness(t)
	defer h.Cleanup()
	s := seedPassengerViaAdminBranch(t, h.Admin, h.Pool, h.TenantID)
	req, _ := http.NewRequest(http.MethodGet, h.Viewer+"/api/v1/passengers/"+s.PassengerID.String(), nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&wrap))
	_, ok := wrap["data"].(map[string]any)
	require.True(t, ok)
}

func TestRBAC_Viewer_GetRoutesPickupPoints(t *testing.T) {
	h := setupPassengerMultiRoleHarness(t)
	defer h.Cleanup()
	s := seedPassengerViaAdminBranch(t, h.Admin, h.Pool, h.TenantID)
	req, _ := http.NewRequest(http.MethodGet, h.Viewer+"/api/v1/routes/"+s.RouteID.String()+"/pickup-points", nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&wrap))
	_, ok := wrap["data"].([]any)
	require.True(t, ok)
}

func TestRBAC_Operations_PostPassengers(t *testing.T) {
	h := setupPassengerMultiRoleHarness(t)
	defer h.Cleanup()
	body := map[string]any{"name": "X", "client_id": uuid.NewString(), "pickup_point_id": uuid.NewString(),
		"residential_street": "R", "residential_city": "C", "residential_state": "SP"}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, h.Ops+"/api/v1/passengers", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require403ForbiddenEnvelope(t, resp)
}

// modulo-passageiros.md §3: operations — apenas leitura de passageiros; PATCH status exige passenger.manage (0002 não concede a operations).
func TestRBAC_Operations_PatchPassengersStatus(t *testing.T) {
	h := setupPassengerMultiRoleHarness(t)
	defer h.Cleanup()
	s := seedPassengerViaAdminBranch(t, h.Admin, h.Pool, h.TenantID)
	raw, _ := json.Marshal(map[string]any{"status": "inactive"})
	req, _ := http.NewRequest(http.MethodPatch, h.Ops+"/api/v1/passengers/"+s.PassengerID.String(), bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require403ForbiddenEnvelope(t, resp)
}

func TestRBAC_Operations_GetPassengersId(t *testing.T) {
	h := setupPassengerMultiRoleHarness(t)
	defer h.Cleanup()
	s := seedPassengerViaAdminBranch(t, h.Admin, h.Pool, h.TenantID)
	req, _ := http.NewRequest(http.MethodGet, h.Ops+"/api/v1/passengers/"+s.PassengerID.String(), nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestRBAC_Operations_GetRoutesPickupPoints(t *testing.T) {
	h := setupPassengerMultiRoleHarness(t)
	defer h.Cleanup()
	s := seedPassengerViaAdminBranch(t, h.Admin, h.Pool, h.TenantID)
	req, _ := http.NewRequest(http.MethodGet, h.Ops+"/api/v1/routes/"+s.RouteID.String()+"/pickup-points", nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

// ── Bolsa / has_route / import / move-route (módulo 07 + 0024) ──

func seedBagPassenger(t *testing.T, pool *pgxpool.Pool, tenantID, clientID uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	uid := seedUser(t, pool, tenantID)
	passID := uuid.New()
	_, err := pool.Exec(ctx,
		`INSERT INTO passengers (id, tenant_id, user_id, client_id, pickup_point_id, name, document,
			residential_street, residential_city, residential_state, status)
		 VALUES ($1,$2,$3,$4,NULL,$5,NULL,'Rua Bolsa','São Paulo','SP','active')`,
		passID, tenantID, uid, clientID, "Colaborador Bolsa",
	)
	require.NoError(t, err)
	return passID
}

func createSecondRouteWithSameClient(t *testing.T, pool *pgxpool.Pool, tenantID, clientID uuid.UUID) (routeID, pickupID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	u := seedUser(t, pool, tenantID)
	v := seedVehicle(t, pool, tenantID, "ZZZ9K99", 10)
	d := seedDriver(t, pool, tenantID, u)
	routeID = uuid.New()
	ic := fmt.Sprintf("R2-%s", strings.ReplaceAll(routeID.String(), "-", "")[:12])
	rc := fmt.Sprintf("RT2-%s", routeID.String()[:8])
	_, err := pool.Exec(ctx,
		`INSERT INTO routes (id, tenant_id, client_id, vehicle_id, driver_id, internal_code, code, name, arrival_deadline, status, operational_status)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,'Rota B','09:00:00','draft','inactive')`,
		routeID, tenantID, clientID, v, d, ic, rc,
	)
	require.NoError(t, err)
	pickupID = uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng)
		 VALUES ($1,$2,$3,1,'P2',-23.52,-46.62)`,
		pickupID, tenantID, routeID,
	)
	require.NoError(t, err)
	return routeID, pickupID
}

func TestRBAC_Viewer_ListPassengers_HasRouteFalse_Forbidden(t *testing.T) {
	h := setupPassengerMultiRoleHarness(t)
	defer h.Cleanup()
	req, _ := http.NewRequest(http.MethodGet, h.Viewer+"/api/v1/passengers?page=1&per_page=20&has_route=false", nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require403ForbiddenEnvelope(t, resp)
}

func TestListPassengers_HasRouteFalse_ReturnsBagPassenger(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	_, _, cid := createRouteWithPickup(t, ts)
	_ = seedBagPassenger(t, ts.Pool, ts.TenantID, cid)

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/passengers?page=1&per_page=20&has_route=false", nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var env map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
	data := env["data"].([]any)
	require.Len(t, data, 1)
	row := data[0].(map[string]any)
	assert.Nil(t, row["route_id"])
}

func TestCreatePassenger_Bag_NoPickupPoint(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	_, _, cid := createRouteWithPickup(t, ts)

	reqBody := map[string]any{
		"name": "Na bolsa", "client_id": cid.String(),
		"residential_street": "Rua A", "residential_city": "City", "residential_state": "SP",
		"residential_lat": -23.51, "residential_lng": -46.61,
	}
	raw, _ := json.Marshal(reqBody)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/passengers", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&wrap))
	pass := wrap["data"].(map[string]any)["passenger"].(map[string]any)
	assert.Nil(t, pass["pickup_point_id"])
	assert.Nil(t, pass["route_id"])
}

func TestMovePassengerToRoute_SetsTargetAwaitingApproval(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	rid1, pid1, cid := createRouteWithPickup(t, ts)
	rid2, pid2 := createSecondRouteWithSameClient(t, ts.Pool, ts.TenantID, cid)

	reqBody := map[string]any{
		"name": "Mover", "client_id": cid.String(), "pickup_point_id": pid1.String(),
		"residential_street": "R", "residential_city": "C", "residential_state": "SP",
	}
	raw, _ := json.Marshal(reqBody)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/passengers", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&wrap))
	passID := wrap["data"].(map[string]any)["passenger"].(map[string]any)["id"].(string)

	move := map[string]any{"target_route_id": rid2.String(), "pickup_point_id": pid2.String()}
	raw, _ = json.Marshal(move)
	req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/passengers/"+passID+"/move-route", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var st1, st2 string
	require.NoError(t, ts.Pool.QueryRow(context.Background(),
		`SELECT approval_status FROM routes WHERE id = $1`, rid1).Scan(&st1))
	require.NoError(t, ts.Pool.QueryRow(context.Background(),
		`SELECT approval_status FROM routes WHERE id = $1`, rid2).Scan(&st2))
	assert.Equal(t, "awaiting_approval", st1)
	assert.Equal(t, "awaiting_approval", st2)
	_ = pid1
}

func TestCreatePickup_MissingPassengerIDs_Returns400(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	rid, _, _ := createRouteWithPickup(t, ts)

	body := map[string]any{"reference_name": "X", "lat": -23.51, "lng": -46.61}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/routes/"+rid.String()+"/pickup-points", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestListPassengers_HasPickupPointFalse_ReturnsSemParada(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	rid, _, cid := createRouteWithPickup(t, ts)
	_ = createPassengerOnRouteOnly(t, ts.URL, rid, cid, "SemParadaList")

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/passengers?page=1&per_page=20&has_pickup_point=false&client_id="+cid.String(), nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var env map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
	data := env["data"].([]any)
	require.NotEmpty(t, data)
	row := data[0].(map[string]any)
	assert.NotNil(t, row["route_id"])
	assert.Nil(t, row["pickup_point_id"])
	assert.Equal(t, false, row["has_pickup_point"])
}

func TestMovePassengerToRoute_WithoutPickup_SemParada(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	_, _, cid := createRouteWithPickup(t, ts)
	rid2, _ := createSecondRouteWithSameClient(t, ts.Pool, ts.TenantID, cid)
	passID := seedBagPassenger(t, ts.Pool, ts.TenantID, cid)

	move := map[string]any{"target_route_id": rid2.String()}
	raw, _ := json.Marshal(move)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/passengers/"+passID.String()+"/move-route", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var routeID *uuid.UUID
	var pickupID *uuid.UUID
	require.NoError(t, ts.Pool.QueryRow(context.Background(),
		`SELECT route_id, pickup_point_id FROM passengers WHERE id = $1`, passID,
	).Scan(&routeID, &pickupID))
	require.NotNil(t, routeID)
	assert.Equal(t, rid2, *routeID)
	assert.Nil(t, pickupID)
}

func TestDeactivatePassenger_DeletesOrphanPickup(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	rid, pid, cid := createRouteWithPickup(t, ts)
	passID := createPassengerOn(t, ts.URL, rid, pid, cid, "UnicoNaParada")

	raw, _ := json.Marshal(map[string]any{"status": "inactive"})
	req, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/v1/passengers/"+passID.String(), bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var n int
	require.NoError(t, ts.Pool.QueryRow(context.Background(),
		`SELECT COUNT(*)::int FROM pickup_points WHERE id = $1`, pid,
	).Scan(&n))
	assert.Equal(t, 0, n)
}

func TestCreatePickup_HappyPath_AssignsPassenger(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	rid, _, cid := createRouteWithPickup(t, ts)
	passID := createPassengerOnRouteOnly(t, ts.URL, rid, cid, "ParaNovaParada")

	body := map[string]any{
		"reference_name": "Nova parada", "lat": -23.5020, "lng": -46.6020,
		"passenger_ids": []string{passID.String()},
	}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/routes/"+rid.String()+"/pickup-points", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	var ppID uuid.UUID
	require.NoError(t, ts.Pool.QueryRow(context.Background(),
		`SELECT pickup_point_id FROM passengers WHERE id = $1`, passID,
	).Scan(&ppID))
	assert.NotEqual(t, uuid.Nil, ppID)
}

func TestUpdatePassenger_Name(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	rid, pid, cid := createRouteWithPickup(t, ts)
	passID := createPassengerOn(t, ts.URL, rid, pid, cid, "Antes")

	nm := "Depois"
	raw, _ := json.Marshal(map[string]any{"name": &nm})
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/passengers/"+passID.String(), bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var name string
	require.NoError(t, ts.Pool.QueryRow(context.Background(),
		`SELECT name FROM passengers WHERE id = $1`, passID,
	).Scan(&name))
	assert.Equal(t, "Depois", name)
}

func TestRegenerateActivation_ReturnsCode(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	rid, pid, cid := createRouteWithPickup(t, ts)
	passID := createPassengerOn(t, ts.URL, rid, pid, cid, "Regen")

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/passengers/"+passID.String()+"/regenerate-activation", http.NoBody)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&wrap))
	code := wrap["data"].(map[string]any)["activation_code"].(string)
	assert.Len(t, code, 6)
}

func TestPatchPassengerPickupPoint_SameRoute(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	ctx := context.Background()
	rid, pid1, cid := createRouteWithPickup(t, ts)

	pid2 := uuid.New()
	_, err := ts.Pool.Exec(ctx,
		`INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng)
		 VALUES ($1,$2,$3,2,'P2',-23.56,-46.64)`, pid2, ts.TenantID, rid,
	)
	require.NoError(t, err)

	pass1 := createPassengerOn(t, ts.URL, rid, pid1, cid, "MovePickup1")
	_ = createPassengerOn(t, ts.URL, rid, pid1, cid, "MovePickup2")

	raw, _ := json.Marshal(map[string]any{"pickup_point_id": pid2.String()})
	req, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/v1/passengers/"+pass1.String()+"/pickup-point", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var got uuid.UUID
	require.NoError(t, ts.Pool.QueryRow(ctx, `SELECT pickup_point_id FROM passengers WHERE id = $1`, pass1).Scan(&got))
	assert.Equal(t, pid2, got)
}

func TestReorderPickupPoints_HappyPath(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	ctx := context.Background()
	rid, pid1, _ := createRouteWithPickup(t, ts)

	pid2 := uuid.New()
	_, err := ts.Pool.Exec(ctx,
		`INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng)
		 VALUES ($1,$2,$3,2,'P2',-23.56,-46.64)`, pid2, ts.TenantID, rid,
	)
	require.NoError(t, err)

	body := map[string]any{"pickup_point_ids": []string{pid2.String(), pid1.String()}}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/routes/"+rid.String()+"/pickup-points/reorder", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var seq1, seq2 int
	require.NoError(t, ts.Pool.QueryRow(ctx, `SELECT sequence_order FROM pickup_points WHERE id = $1`, pid2).Scan(&seq1))
	require.NoError(t, ts.Pool.QueryRow(ctx, `SELECT sequence_order FROM pickup_points WHERE id = $1`, pid1).Scan(&seq2))
	assert.Equal(t, 1, seq1)
	assert.Equal(t, 2, seq2)
}

func TestGetMyRouteStatus_ForbiddenForNonPassenger(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/passengers/me/route-status", nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func TestListPassengers_HasRouteFalse_RequiresBagRead(t *testing.T) {
	ts := setupPassengerTestServer(t, "operations")
	defer ts.Cleanup()
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/passengers?page=1&per_page=20&has_route=false", nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func TestListPassengers_InvalidStatus_BadRequest(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/passengers?page=1&per_page=20&status=bogus", nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestGetPickupPoint_OK(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	rid, pid, _ := createRouteWithPickup(t, ts)
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/routes/"+rid.String()+"/pickup-points/"+pid.String(), nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestUpdatePickupPoint_ReferenceName(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	rid, pid, _ := createRouteWithPickup(t, ts)
	raw, _ := json.Marshal(map[string]any{"reference_name": "Renamed"})
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/routes/"+rid.String()+"/pickup-points/"+pid.String(), bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestDeletePickupPoint_NoActivePassengers(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	ctx := context.Background()
	rid, _, _ := createRouteWithPickup(t, ts)
	orphan := uuid.New()
	_, err := ts.Pool.Exec(ctx,
		`INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng)
		 VALUES ($1,$2,$3,2,'Orfa',-23.56,-46.64)`, orphan, ts.TenantID, rid,
	)
	require.NoError(t, err)
	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/v1/routes/"+rid.String()+"/pickup-points/"+orphan.String(), nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
}

func TestPatchPassengerStatus_Inactive(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	rid, pid, cid := createRouteWithPickup(t, ts)
	passID := createPassengerOn(t, ts.URL, rid, pid, cid, "Inativar")
	raw, _ := json.Marshal(map[string]any{"status": "inactive"})
	req, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/v1/passengers/"+passID.String(), bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func seedPassengerUserLinked(t *testing.T, pool *pgxpool.Pool, tenantID, userID, clientID, routeID, pickupID uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	passID := uuid.New()
	_, err := pool.Exec(ctx,
		`INSERT INTO passengers (id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, residential_street, residential_city, residential_state, status, geocode_quality)
		 VALUES ($1,$2,$3,$4,$5,$6,'Self','R','C','SP','active','none')`,
		passID, tenantID, userID, clientID, routeID, pickupID,
	)
	require.NoError(t, err)
	return passID
}

func seedInProgressRouteExecution(t *testing.T, pool *pgxpool.Pool, tenantID, routeID, vehicleID, driverID, passID uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	reader := passengerinfra.NewPassengerRouteExecutionReader(pool)
	opDate, err := reader.OperationalDateForTenant(ctx, tenantID)
	require.NoError(t, err)

	journeyID := uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO driver_journeys (id, tenant_id, driver_id, operational_date, status, started_at)
		 VALUES ($1,$2,$3,$4::date,'active',now())`,
		journeyID, tenantID, driverID, opDate,
	)
	require.NoError(t, err)

	execID := uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO route_executions (
			id, tenant_id, journey_id, route_id, operational_date, direction,
			effective_vehicle_id, effective_driver_id, status, started_at
		) VALUES ($1,$2,$3,$4,$5::date,'outbound',$6,$7,'in_progress',now())`,
		execID, tenantID, journeyID, routeID, opDate, vehicleID, driverID,
	)
	require.NoError(t, err)

	_, err = pool.Exec(ctx,
		`INSERT INTO execution_events (id, tenant_id, journey_id, route_execution_id, passenger_id, event_type, client_event_id, device_occurred_at)
		 VALUES ($1,$2,$3,$4,$5,'passenger_boarded',$6,now())`,
		uuid.New(), tenantID, journeyID, execID, passID, uuid.New(),
	)
	require.NoError(t, err)
	return execID
}

func TestGetMyRouteStatus_PassengerRole_ActiveExecution(t *testing.T) {
	ts := setupPassengerTestServer(t, "passenger")
	defer ts.Cleanup()
	ctx := context.Background()
	rid, pid, cid := createRouteWithPickup(t, ts)

	var vehicleID, driverID uuid.UUID
	require.NoError(t, ts.Pool.QueryRow(ctx, `SELECT vehicle_id, driver_id FROM routes WHERE id = $1`, rid).Scan(&vehicleID, &driverID))

	passID := seedPassengerUserLinked(t, ts.Pool, ts.TenantID, ts.AdminUID, cid, rid, pid)
	_ = seedInProgressRouteExecution(t, ts.Pool, ts.TenantID, rid, vehicleID, driverID, passID)

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/passengers/me/route-status", nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&wrap))
	data := wrap["data"].(map[string]any)
	assert.Equal(t, true, data["route_active"])
	assert.Equal(t, "collected", data["collection_status"])
	require.NotNil(t, data["pickup_point"])
}

func TestListPassengers_SearchAndFilters(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	rid, pid, cid := createRouteWithPickup(t, ts)
	_ = createPassengerOn(t, ts.URL, rid, pid, cid, "BuscaUnica")

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/passengers?page=1&per_page=20&status=active&has_route=true&has_pickup_point=true&q=BuscaUnica&client_id="+cid.String()+"&route_id="+rid.String(), nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&wrap))
	data := wrap["data"].([]any)
	require.Len(t, data, 1)
}

func TestListPassengers_InvalidClientID(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/passengers?page=1&per_page=20&client_id=not-a-uuid", nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestPatchPassengerStatus_ReactivateActive(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	rid, pid, cid := createRouteWithPickup(t, ts)
	passID := createPassengerOn(t, ts.URL, rid, pid, cid, "Reativar")

	raw, _ := json.Marshal(map[string]any{"status": "inactive"})
	req, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/v1/passengers/"+passID.String(), bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	raw, _ = json.Marshal(map[string]any{"status": "active"})
	req, _ = http.NewRequest(http.MethodPatch, ts.URL+"/api/v1/passengers/"+passID.String(), bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestPatchPickupPoint_InvalidPickupID(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	rid, pid, cid := createRouteWithPickup(t, ts)
	passID := createPassengerOn(t, ts.URL, rid, pid, cid, "BadPatch")

	raw, _ := json.Marshal(map[string]any{"pickup_point_id": "not-uuid"})
	req, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/v1/passengers/"+passID.String()+"/pickup-point", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestMovePassengerToRoute_InvalidTargetRoute(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	rid, pid, cid := createRouteWithPickup(t, ts)
	passID := createPassengerOn(t, ts.URL, rid, pid, cid, "MoveBad")

	raw, _ := json.Marshal(map[string]any{"target_route_id": "bad", "pickup_point_id": pid.String()})
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/passengers/"+passID.String()+"/move-route", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	_ = rid
}

func TestMovePassengerToRoute_InvalidPickupID(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	rid, pid, cid := createRouteWithPickup(t, ts)
	passID := createPassengerOn(t, ts.URL, rid, pid, cid, "MoveBadPickup")
	rid2, _ := createSecondRouteWithSameClient(t, ts.Pool, ts.TenantID, cid)

	raw, _ := json.Marshal(map[string]any{"target_route_id": rid2.String(), "pickup_point_id": "bad-id"})
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/passengers/"+passID.String()+"/move-route", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	_ = rid
}

func TestUpdatePassenger_GeocodeQualityAndNotes(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	rid, pid, cid := createRouteWithPickup(t, ts)
	passID := createPassengerOn(t, ts.URL, rid, pid, cid, "FullUpdate")

	notes := "obs"
	gq := "partial"
	raw, _ := json.Marshal(map[string]any{
		"geocode_quality": gq,
		"notes":           notes,
		"residential_zip": "01310100",
	})
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/passengers/"+passID.String(), bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestReorderPickupPoints_WrongLength(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	ctx := context.Background()
	rid, pid1, _ := createRouteWithPickup(t, ts)

	pid2 := uuid.New()
	_, err := ts.Pool.Exec(ctx,
		`INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng)
		 VALUES ($1,$2,$3,2,'P2',-23.56,-46.64)`, pid2, ts.TenantID, rid,
	)
	require.NoError(t, err)

	body := map[string]any{"pickup_point_ids": []string{pid1.String()}}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/routes/"+rid.String()+"/pickup-points/reorder", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestGetPassenger_InvalidUUID(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/passengers/not-a-uuid", nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestPatchPassengerStatus_InvalidJSON(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	req, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/v1/passengers/"+uuid.NewString(), bytes.NewReader([]byte("{")))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestListPickups_EmptyRoute(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	clientID := seedClient(t, ts.Pool, ts.TenantID, "77888999000155")
	uid := seedUser(t, ts.Pool, ts.TenantID)
	vid := seedVehicle(t, ts.Pool, ts.TenantID, "EMP1D23", 5)
	did := seedDriver(t, ts.Pool, ts.TenantID, uid)
	routeID := uuid.New()
	ic := fmt.Sprintf("R-empty-%s", strings.ReplaceAll(routeID.String(), "-", ""))
	_, err := ts.Pool.Exec(context.Background(),
		`INSERT INTO routes (id, tenant_id, client_id, vehicle_id, driver_id, internal_code, code, name, arrival_deadline, status, operational_status)
		 VALUES ($1,$2,$3,$4,$5,$6,'RT-E','Empty','08:00:00','draft','inactive')`,
		routeID, ts.TenantID, clientID, vid, did, ic,
	)
	require.NoError(t, err)

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/routes/"+routeID.String()+"/pickup-points", nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestGetMyRouteStatus_PassengerRole_NoActiveExecution(t *testing.T) {
	ts := setupPassengerTestServer(t, "passenger")
	defer ts.Cleanup()
	rid, pid, cid := createRouteWithPickup(t, ts)
	_ = seedPassengerUserLinked(t, ts.Pool, ts.TenantID, ts.AdminUID, cid, rid, pid)

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/passengers/me/route-status", nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var wrap map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&wrap))
	data := wrap["data"].(map[string]any)
	assert.Equal(t, false, data["route_active"])
	assert.Equal(t, "pending", data["collection_status"])
	require.NotNil(t, data["pickup_point"])
}

func TestCreatePassenger_DuplicateDocument_Conflict(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	rid, pid, cid := createRouteWithPickup(t, ts)
	doc := "390.533.447-05"

	body := map[string]any{
		"name": "Primeiro", "client_id": cid.String(), "pickup_point_id": pid.String(), "document": doc,
		"residential_street": "R", "residential_city": "C", "residential_state": "SP",
	}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/passengers", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	body["name"] = "Segundo"
	raw, _ = json.Marshal(body)
	req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/passengers", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusConflict, resp.StatusCode)
	_ = rid
}

func TestCreatePassenger_InvalidRouteID(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	_, pid, cid := createRouteWithPickup(t, ts)

	body := map[string]any{
		"name": "BadRoute", "client_id": cid.String(), "pickup_point_id": pid.String(), "route_id": "not-uuid",
		"residential_street": "R", "residential_city": "C", "residential_state": "SP",
	}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/passengers", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestUpdatePickupPoint_LatLng(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	rid, pid, _ := createRouteWithPickup(t, ts)
	raw, _ := json.Marshal(map[string]any{"lat": -23.551, "lng": -46.641, "address_description": "Esquina"})
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/routes/"+rid.String()+"/pickup-points/"+pid.String(), bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestListPassengers_InvalidHasRouteValue(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/passengers?page=1&per_page=20&has_route=maybe", nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestCreatePassenger_InvalidPickupPointID(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	_, _, cid := createRouteWithPickup(t, ts)
	body := map[string]any{
		"name": "BadPickup", "client_id": cid.String(), "pickup_point_id": "not-uuid",
		"residential_street": "R", "residential_city": "C", "residential_state": "SP",
	}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/passengers", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestListPassengers_InvalidRouteID(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/passengers?page=1&per_page=20&route_id=not-a-uuid", nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestCreatePassenger_InvalidClientID(t *testing.T) {
	ts := setupPassengerTestServer(t, "tenant_admin")
	defer ts.Cleanup()
	_, pid, _ := createRouteWithPickup(t, ts)
	body := map[string]any{
		"name": "BadClient", "client_id": "not-uuid", "pickup_point_id": pid.String(),
		"residential_street": "R", "residential_city": "C", "residential_state": "SP",
	}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/passengers", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}
