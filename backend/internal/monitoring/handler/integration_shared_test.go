//go:build integration

package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"

	mapp "github.com/FlavioVilaca/tracking/internal/monitoring/application"
	monhandler "github.com/FlavioVilaca/tracking/internal/monitoring/handler"
	minfra "github.com/FlavioVilaca/tracking/internal/monitoring/infrastructure"
	platformintegrationtest "github.com/FlavioVilaca/tracking/internal/platform/integrationtest"
	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
	rexecinfra "github.com/FlavioVilaca/tracking/internal/routeexecution/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

var (
	sharedPool        *pgxpool.Pool
	sharedPGContainer testcontainers.Container
)

func TestMain(m *testing.M) {
	ctx := context.Background()

	pool, pgContainer, err := platformintegrationtest.StartPostgresContainer(ctx)
	if err != nil {
		log.Printf("skipping monitoring handler integration tests: %v", err)
		os.Exit(0)
	}
	sharedPGContainer = pgContainer
	if err := platformintegrationtest.ApplyMigrations(ctx, pool, testfixtures.MigrationPathsRelative()); err != nil {
		pool.Close()
		_ = pgContainer.Terminate(ctx)
		log.Fatalf("migrations: %v", err)
	}
	sharedPool = pool

	code := m.Run()

	pool.Close()
	_ = pgContainer.Terminate(ctx)
	os.Exit(code)
}

func requireSharedPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if sharedPool == nil {
		t.Skip("postgres container not available (TestMain skipped)")
	}
	return sharedPool
}

type monFixture struct {
	TenantID  uuid.UUID
	ClientID  uuid.UUID
	VehicleID uuid.UUID
	DriverID  uuid.UUID
	RouteID   uuid.UUID
	JourneyID uuid.UUID
	ExecID    uuid.UUID
	PickupID  uuid.UUID
	OpDay     time.Time
}

func seedMonitoringExecution(t *testing.T, pool *pgxpool.Pool, opDay time.Time) monFixture {
	t.Helper()
	ctx := context.Background()
	tid := testfixtures.SeedTenant(t, pool, "MonH", testfixtures.FreshTenantCNPJ())
	drvUser := testfixtures.SeedUser(t, pool, tid)
	cid := testfixtures.SeedClient(t, pool, tid, testfixtures.FreshClientCNPJ())
	vid := testfixtures.SeedVehicle(t, pool, tid, testfixtures.FreshPlate("M10"), 20, "active")
	did := testfixtures.SeedDriver(t, pool, tid, drvUser, "active")
	rid := testfixtures.SeedPublishedRoute(t, pool, tid, cid, vid, did)

	ppID := uuid.New()
	_, err := pool.Exec(ctx,
		`INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng)
		 VALUES ($1,$2,$3,1,'PP-Mon',-23.55,-46.63)`,
		ppID, tid, rid,
	)
	require.NoError(t, err)

	rexRepo := rexecinfra.NewPostgres(pool)
	journey := rexecd.DriverJourney{
		ID: uuid.New(), TenantID: tid, DriverID: did, OperationalDate: opDay,
		Status: rexecd.JourneyActive, StartedAt: time.Now().UTC(),
	}
	require.NoError(t, rexRepo.InsertJourney(ctx, &journey))
	pub := 1
	ex := rexecd.RouteExecution{
		ID: uuid.New(), TenantID: tid, JourneyID: journey.ID, RouteID: rid,
		OperationalDate: opDay, Direction: rexecd.DirectionOutbound,
		EffectiveVehicleID: vid, EffectiveDriverID: did, Status: rexecd.ExecInProgress,
		RoutePublishedVersion: &pub,
	}
	require.NoError(t, rexRepo.InsertExecution(ctx, &ex))

	return monFixture{
		TenantID:  tid,
		ClientID:  cid,
		VehicleID: vid,
		DriverID:  did,
		RouteID:   rid,
		JourneyID: journey.ID,
		ExecID:    ex.ID,
		PickupID:  ppID,
		OpDay:     opDay,
	}
}

func seedBoardingEvents(t *testing.T, pool *pgxpool.Pool, fx monFixture) {
	t.Helper()
	ctx := context.Background()
	u1 := testfixtures.SeedUser(t, pool, fx.TenantID)
	u2 := testfixtures.SeedUser(t, pool, fx.TenantID)
	p1, p2 := uuid.New(), uuid.New()
	for _, row := range []struct {
		id     uuid.UUID
		userID uuid.UUID
		name   string
	}{
		{p1, u1, "BoardA"},
		{p2, u2, "BoardB"},
	} {
		_, err := pool.Exec(ctx,
			`INSERT INTO passengers (id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, residential_street, residential_city, residential_state, status)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,'Rua','City','SP','active')`,
			row.id, fx.TenantID, row.userID, fx.ClientID, fx.RouteID, fx.PickupID, row.name,
		)
		require.NoError(t, err)
	}

	rexRepo := rexecinfra.NewPostgres(pool)
	jid := fx.JourneyID
	ridExec := fx.ExecID
	evBoard := rexecd.ExecutionEvent{
		ID: uuid.New(), TenantID: fx.TenantID, JourneyID: &jid, RouteExecutionID: &ridExec,
		EventType: rexecd.EventPassengerBoarded, PassengerID: &p1, PickupPointID: &fx.PickupID,
		ClientEventID: uuid.New(), DeviceOccurredAt: time.Now().UTC(),
	}
	require.NoError(t, rexRepo.InsertEvent(ctx, &evBoard))
	evAbs := rexecd.ExecutionEvent{
		ID: uuid.New(), TenantID: fx.TenantID, JourneyID: &jid, RouteExecutionID: &ridExec,
		EventType: rexecd.EventPassengerAbsent, PassengerID: &p2, PickupPointID: &fx.PickupID,
		ClientEventID: uuid.New(), DeviceOccurredAt: time.Now().UTC(),
	}
	require.NoError(t, rexRepo.InsertEvent(ctx, &evAbs))
}

func setVehicleLivePosition(t *testing.T, pool *pgxpool.Pool, tenantID, vehicleID, journeyID uuid.UUID) {
	t.Helper()
	recAt := time.Now().UTC()
	_, err := pool.Exec(context.Background(), `
INSERT INTO vehicle_live_position (tenant_id, vehicle_id, journey_id, recorded_at, received_at, lat, lng, speed_kmh)
VALUES ($1, $2, $3, $4, $4, -23.55, -46.63, 30)
ON CONFLICT (tenant_id, vehicle_id) DO UPDATE SET
  recorded_at = EXCLUDED.recorded_at, received_at = EXCLUDED.received_at,
  lat = EXCLUDED.lat, lng = EXCLUDED.lng, speed_kmh = EXCLUDED.speed_kmh`,
		tenantID, vehicleID, journeyID, recAt)
	require.NoError(t, err)
}

func newMonitoringServer(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID) *httptest.Server {
	t.Helper()
	reader := minfra.NewPostgresLiveReader(pool)
	cache := minfra.NewPostgresPositionCache(pool)
	snapUC := mapp.NewGetLiveSnapshotUseCase(reader, cache, 5*time.Minute, nil)
	boardUC := mapp.NewGetExecutionBoardUseCase(reader)
	h := monhandler.New(snapUC, boardUC, 5*time.Minute)
	r := chi.NewRouter()
	r.Use(tenantMW(tenantID))
	r.Mount("/api/v1/monitoring", h.Routes())
	return httptest.NewServer(r)
}

func doMonitoringGET(t *testing.T, url string) *http.Response {
	t.Helper()
	resp, err := http.Get(url)
	require.NoError(t, err)
	return resp
}

func readMonitoringBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return string(b)
}

func doMonitoringJSON(t *testing.T, method, url string, body any) *http.Response {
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
