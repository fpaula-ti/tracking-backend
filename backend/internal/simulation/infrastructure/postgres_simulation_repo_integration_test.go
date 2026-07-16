//go:build integration

package infrastructure_test

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"

	platformintegrationtest "github.com/FlavioVilaca/tracking/internal/platform/integrationtest"
	notifinfra "github.com/FlavioVilaca/tracking/internal/platform/notification/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
	siminfra "github.com/FlavioVilaca/tracking/internal/simulation/infrastructure"
)

var (
	sharedPool        *pgxpool.Pool
	sharedPGContainer testcontainers.Container
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	pool, pgContainer, err := platformintegrationtest.StartPostgresContainer(ctx)
	if err != nil {
		log.Printf("skipping simulation infra integration tests: %v", err)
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

func requirePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if sharedPool == nil {
		t.Skip("postgres not available")
	}
	return sharedPool
}

func TestSimulationRepository_createGetSaveResult(t *testing.T) {
	pool := requirePool(t)
	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "SimRepo", testfixtures.FreshTenantCNPJ())
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID,
		testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("SR"), 10, "active"),
		testfixtures.SeedDriver(t, pool, tenantID, userID, "active"),
	)

	repo := siminfra.NewSimulationRepository(pool)
	sim, err := domain.NewRouteSimulation(
		tenantID, clientID, "Repo test", "", domain.SimTypeMerge, []uuid.UUID{routeID}, json.RawMessage(`{}`), userID,
	)
	require.NoError(t, err)
	require.NoError(t, repo.Create(ctx, sim))

	got, err := repo.GetByID(ctx, tenantID, sim.ID)
	require.NoError(t, err)
	require.Equal(t, domain.StatusGenerated, got.Status)

	kmBefore := 10.0
	kmAfter := 8.0
	savings := 5.0
	conf := 20.0
	require.NoError(t, repo.SaveResult(ctx, &domain.SimulationResult{
		ID: uuid.New(), TenantID: tenantID, SimulationID: sim.ID,
		KmBefore: &kmBefore, KmAfter: &kmAfter, EstimatedSavings: &savings, ConfidenceIntervalPct: &conf,
		ProposedRoutes: domain.ProposedRoutes{Routes: []domain.ProposedRoute{{Km: 8}}},
		Disclaimers:    domain.DefaultDisclaimers(),
	}))
	res, err := repo.GetResult(ctx, tenantID, sim.ID)
	require.NoError(t, err)
	require.NotNil(t, res.KmAfter)
}

func TestStaleDataDetector_detectsRouteUpdate(t *testing.T) {
	pool := requirePool(t)
	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "SimStale", testfixtures.FreshTenantCNPJ())
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID,
		testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("ST"), 10, "active"),
		testfixtures.SeedDriver(t, pool, tenantID, userID, "active"),
	)

	var captured time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT updated_at FROM routes WHERE id = $1`, routeID).Scan(&captured))
	snaps := []domain.InputSnapshot{{
		TenantID: tenantID, EntityType: domain.EntityTypeRoute, EntityID: routeID, CapturedEntityUpdatedAt: captured,
	}}
	detector := siminfra.NewStaleDataDetector(pool)
	stale, ids, err := detector.HasStaleEntities(ctx, snaps)
	require.NoError(t, err)
	require.False(t, stale)

	_, err = pool.Exec(ctx, `UPDATE routes SET name = name || ' x', updated_at = now() WHERE id = $1`, routeID)
	require.NoError(t, err)
	stale, ids, err = detector.HasStaleEntities(ctx, snaps)
	require.NoError(t, err)
	require.True(t, stale)
	require.Contains(t, ids, routeID)
}

func TestStaleDataDetector_passengerAndVehicleSnapshots(t *testing.T) {
	pool := requirePool(t)
	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "SimStalePV", testfixtures.FreshTenantCNPJ())
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("SV"), 10, "active")
	driverID := testfixtures.SeedDriver(t, pool, tenantID, userID, "active")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID, driverID)
	passengerUser := testfixtures.SeedUser(t, pool, tenantID)
	passengerID := uuid.New()
	_, err := pool.Exec(ctx, `
		INSERT INTO passengers (
			id, tenant_id, user_id, client_id, pickup_point_id, name,
			residential_street, residential_city, residential_state, status, route_id
		) VALUES ($1,$2,$3,$4,NULL,'Pax','Rua','Cidade','SP','active',$5)
	`, passengerID, tenantID, passengerUser, clientID, routeID)
	require.NoError(t, err)

	var vehicleUpdated, passengerUpdated time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT updated_at FROM vehicles WHERE id = $1`, vehicleID).Scan(&vehicleUpdated))
	require.NoError(t, pool.QueryRow(ctx, `SELECT updated_at FROM passengers WHERE id = $1`, passengerID).Scan(&passengerUpdated))

	detector := siminfra.NewStaleDataDetector(pool)
	stale, ids, err := detector.HasStaleEntities(ctx, []domain.InputSnapshot{
		{TenantID: tenantID, EntityType: domain.EntityTypeVehicle, EntityID: vehicleID, CapturedEntityUpdatedAt: vehicleUpdated},
		{TenantID: tenantID, EntityType: domain.EntityTypePassenger, EntityID: passengerID, CapturedEntityUpdatedAt: passengerUpdated},
	})
	require.NoError(t, err)
	require.False(t, stale)
	require.Empty(t, ids)
}

func TestFinancialBaselineReader_noSnapshot(t *testing.T) {
	pool := requirePool(t)
	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "SimBase", testfixtures.FreshTenantCNPJ())
	reader := siminfra.NewFinancialBaselineReader(pool)
	_, ok, err := reader.LatestCostPerKm(ctx, tenantID, uuid.New())
	require.NoError(t, err)
	require.False(t, ok)
}

func TestSimulationRepository_listUpdateSnapshotsScheduledImplemented(t *testing.T) {
	pool := requirePool(t)
	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "SimLife", testfixtures.FreshTenantCNPJ())
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID,
		testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("LF"), 10, "active"),
		testfixtures.SeedDriver(t, pool, tenantID, userID, "active"),
	)

	repo := siminfra.NewSimulationRepository(pool)
	sim, err := domain.NewRouteSimulation(
		tenantID, clientID, "Lifecycle", "desc", domain.SimTypeMerge, []uuid.UUID{routeID}, json.RawMessage(`{}`), userID,
	)
	require.NoError(t, err)
	require.NoError(t, repo.Create(ctx, sim))

	status := domain.StatusProposed
	items, total, err := repo.List(ctx, tenantID, domain.SimulationFilter{
		ClientID: &clientID, Status: &status, Limit: 10,
	})
	require.NoError(t, err)
	require.Equal(t, int64(0), total)
	require.Empty(t, items)

	allStatus := domain.StatusGenerated
	items, total, err = repo.List(ctx, tenantID, domain.SimulationFilter{Status: &allStatus, Limit: 10})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, items, 1)

	var routeUpdated time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT updated_at FROM routes WHERE id = $1`, routeID).Scan(&routeUpdated))
	require.NoError(t, repo.SaveInputSnapshots(ctx, []domain.InputSnapshot{{
		ID: uuid.New(), TenantID: tenantID, SimulationID: sim.ID,
		EntityType: domain.EntityTypeRoute, EntityID: routeID, CapturedEntityUpdatedAt: routeUpdated,
	}}))
	snaps, err := repo.GetInputSnapshots(ctx, sim.ID)
	require.NoError(t, err)
	require.Len(t, snaps, 1)

	require.NoError(t, repo.UpdateStatus(ctx, tenantID, sim.ID, domain.StatusTransition{To: domain.StatusProposed}))

	km := 5.0
	require.NoError(t, repo.SaveResult(ctx, &domain.SimulationResult{
		ID: uuid.New(), TenantID: tenantID, SimulationID: sim.ID,
		KmBefore: &km, KmAfter: &km,
		ProposedRoutes: domain.ProposedRoutes{Routes: []domain.ProposedRoute{{Km: 5}}},
		Disclaimers:    []string{"est"},
	}))
	require.NoError(t, repo.SetProposalPdfKeys(ctx, tenantID, sim.ID, "int.pdf", "fac.pdf"))

	scheduled := time.Now().UTC().AddDate(0, 0, -1)
	require.NoError(t, repo.UpdateStatus(ctx, tenantID, sim.ID, domain.StatusTransition{
		To: domain.StatusScheduled, ScheduledImplementOn: &scheduled,
	}))
	due, err := repo.GetScheduledDue(ctx, time.Now().UTC())
	require.NoError(t, err)
	require.NotEmpty(t, due)

	require.NoError(t, repo.MarkImplemented(ctx, tenantID, sim.ID, userID, time.Now().UTC()))
	got, err := repo.GetByID(ctx, tenantID, sim.ID)
	require.NoError(t, err)
	require.Equal(t, domain.StatusImplemented, got.Status)
}

func TestRouteAndPassengerReaders(t *testing.T) {
	pool := requirePool(t)
	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "SimRead", testfixtures.FreshTenantCNPJ())
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("RD"), 15, "active")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID,
		testfixtures.SeedDriver(t, pool, tenantID, userID, "active"),
	)

	routes, err := siminfra.NewRouteReader(pool).GetRoutesForSimulation(ctx, tenantID, clientID, []uuid.UUID{routeID})
	require.NoError(t, err)
	require.Len(t, routes, 1)

	caps, err := siminfra.NewVehicleReader(pool).GetCapacities(ctx, tenantID, []uuid.UUID{vehicleID})
	require.NoError(t, err)
	require.Equal(t, 15, caps[vehicleID])

	passengers, err := siminfra.NewPassengerReader(pool).GetActivePassengersByRoute(ctx, tenantID, []uuid.UUID{routeID})
	require.NoError(t, err)
	require.Empty(t, passengers)

	passengerUser := testfixtures.SeedUser(t, pool, tenantID)
	passengerID := uuid.New()
	_, err = pool.Exec(ctx, `
		INSERT INTO passengers (
			id, tenant_id, user_id, client_id, pickup_point_id, name,
			residential_street, residential_city, residential_state,
			residential_lat, residential_lng, status, route_id
		) VALUES ($1,$2,$3,$4,NULL,'Passageiro','Rua A','Cidade','SP',-23.55,-46.63,'active',$5)
	`, passengerID, tenantID, passengerUser, clientID, routeID)
	require.NoError(t, err)
	passengers, err = siminfra.NewPassengerReader(pool).GetActivePassengersByRoute(ctx, tenantID, []uuid.UUID{routeID})
	require.NoError(t, err)
	require.Len(t, passengers, 1)
}

func TestFinancialBaselineReader_withSnapshot(t *testing.T) {
	pool := requirePool(t)
	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "SimFin", testfixtures.FreshTenantCNPJ())
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("FN"), 10, "active")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID,
		testfixtures.SeedDriver(t, pool, tenantID, userID, "active"),
	)
	snapID := uuid.New()
	_, err := pool.Exec(ctx, `
		INSERT INTO consolidation_snapshots (
			id, tenant_id, period_start, period_end, engine_version, inputs_hash, status, created_by, completed_at
		) VALUES ($1,$2,'2026-05-01','2026-05-31','3.0','hash','completed',$3, now())
	`, snapID, tenantID, userID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO consolidation_route_results (
			id, tenant_id, snapshot_id, route_id, useful_km, useful_km_estimated,
			fuel_cost_allocated, maintenance_cost_allocated, driver_cost_allocated, fixed_cost_allocated,
			total_cost, revenue, margin, low_reliability_flag, metrics_extra
		) VALUES ($1,$2,$3,$4, 10.0, false, 1,1,1,1, 40, 100, 10, false, '{}'::jsonb)
	`, uuid.New(), tenantID, snapID, routeID)
	require.NoError(t, err)
	costPerKm, ok, err := siminfra.NewFinancialBaselineReader(pool).LatestCostPerKm(ctx, tenantID, routeID)
	require.NoError(t, err)
	require.True(t, ok)
	f, _ := costPerKm.Float64()
	require.InDelta(t, 4.0, f, 0.01)
}

func TestSimulationRepository_getResult(t *testing.T) {
	pool := requirePool(t)
	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "SimRes", testfixtures.FreshTenantCNPJ())
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID,
		testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("RS"), 10, "active"),
		testfixtures.SeedDriver(t, pool, tenantID, userID, "active"),
	)
	repo := siminfra.NewSimulationRepository(pool)
	sim, err := domain.NewRouteSimulation(
		tenantID, clientID, "Result", "desc", domain.SimTypeMerge, []uuid.UUID{routeID}, json.RawMessage(`{}`), userID,
	)
	require.NoError(t, err)
	require.NoError(t, repo.Create(ctx, sim))
	km := 3.0
	require.NoError(t, repo.SaveResult(ctx, &domain.SimulationResult{
		ID: uuid.New(), TenantID: tenantID, SimulationID: sim.ID,
		KmBefore: &km, KmAfter: &km,
		ProposedRoutes: domain.ProposedRoutes{Routes: []domain.ProposedRoute{{Km: 3}}},
		Disclaimers:    []string{"est"},
	}))
	got, err := repo.GetResult(ctx, tenantID, sim.ID)
	require.NoError(t, err)
	require.NotNil(t, got)
	require.InDelta(t, 3.0, *got.KmBefore, 0.01)
}

func TestPushDispatcherAdapter_noOpFCM(t *testing.T) {
	pool := requirePool(t)
	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "SimPush", testfixtures.FreshTenantCNPJ())
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	driverUser := userID
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("PU"), 10, "active")
	driverID := testfixtures.SeedDriver(t, pool, tenantID, driverUser, "active")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID, driverID)
	passengerUser := testfixtures.SeedUser(t, pool, tenantID)
	passengerID := uuid.New()
	_, err := pool.Exec(ctx, `
		INSERT INTO passengers (
			id, tenant_id, user_id, client_id, pickup_point_id, name,
			residential_street, residential_city, residential_state,
			residential_lat, residential_lng, status, route_id
		) VALUES ($1,$2,$3,$4,NULL,'Pax Push','Rua B','Cidade','SP',-23.55,-46.63,'active',$5)
	`, passengerID, tenantID, passengerUser, clientID, routeID)
	require.NoError(t, err)
	adapter := siminfra.NewPushDispatcherAdapter(pool, notifinfra.NoOpPushDispatcher{})
	scheduled := time.Now().UTC()
	require.NoError(t, adapter.NotifyImplementation(ctx, tenantID, domain.RouteSimulation{
		Name: "n", InputRouteIDs: []uuid.UUID{routeID}, ScheduledImplementOn: &scheduled, CreatedBy: userID,
	}, domain.SimulationResult{}))
}
