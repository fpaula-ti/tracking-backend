//go:build integration

package infrastructure_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
	recinfra "github.com/FlavioVilaca/tracking/internal/recommendation/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

func TestInsightRepository_insertListDismiss(t *testing.T) {
	pool := requirePool(t)
	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "RecRepo", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	repo := recinfra.NewInsightRepository(pool)

	now := time.Now().UTC()
	ins, err := domain.NewInsight(
		tenantID, domain.InsightLowOccupancy, domain.SeverityWarning,
		"Low occ", "Route R-01 at 20%", json.RawMessage(`{"metrics":{"occupancy_pct":20}}`),
		[]uuid.UUID{uuid.New()}, now, now.Add(24*time.Hour),
	)
	require.NoError(t, err)
	require.NoError(t, repo.InsertBatch(ctx, []domain.Insight{*ins}))

	items, total, err := repo.ListActive(ctx, tenantID, domain.InsightFilter{Page: 1, PerPage: 10})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, items, 1)

	dismissed, err := repo.Dismiss(ctx, tenantID, items[0].ID, userID, "ok")
	require.NoError(t, err)
	require.NotNil(t, dismissed.DismissedAt)

	active, total, err := repo.ListActive(ctx, tenantID, domain.InsightFilter{Page: 1, PerPage: 10})
	require.NoError(t, err)
	require.Equal(t, int64(0), total)
	require.Empty(t, active)
}

func TestInsightRepository_carryForward(t *testing.T) {
	pool := requirePool(t)
	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "RecCF", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	repo := recinfra.NewInsightRepository(pool)
	routeID := uuid.New()
	now := time.Now().UTC()

	first, err := domain.NewInsight(
		tenantID, domain.InsightLowOccupancy, domain.SeverityInfo,
		"t", "s", json.RawMessage(`{}`), []uuid.UUID{routeID}, now, now.Add(time.Hour),
	)
	require.NoError(t, err)
	require.NoError(t, repo.InsertBatch(ctx, []domain.Insight{*first}))

	got, _, err := repo.ListActive(ctx, tenantID, domain.InsightFilter{Page: 1, PerPage: 5})
	require.NoError(t, err)
	require.Len(t, got, 1)
	_, err = repo.Dismiss(ctx, tenantID, got[0].ID, userID, "")
	require.NoError(t, err)

	second, err := domain.NewInsight(
		tenantID, domain.InsightLowOccupancy, domain.SeverityInfo,
		"t2", "s2", json.RawMessage(`{}`), []uuid.UUID{routeID}, now.Add(time.Minute), now.Add(2*time.Hour),
	)
	require.NoError(t, err)
	batch := []domain.Insight{*second}
	require.NoError(t, repo.CarryForwardState(ctx, tenantID, batch))
	require.NotNil(t, batch[0].DismissedAt)
	require.NoError(t, repo.InsertBatch(ctx, batch))

	active, total, err := repo.ListActive(ctx, tenantID, domain.InsightFilter{Page: 1, PerPage: 5})
	require.NoError(t, err)
	require.Equal(t, int64(0), total)
	require.Empty(t, active)
}

func TestOccupancyReader_activeRoutes(t *testing.T) {
	pool := requirePool(t)
	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "RecOcc", testfixtures.FreshTenantCNPJ())
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("ROC"), 20, "active")
	driverID := testfixtures.SeedDriver(t, pool, tenantID, userID, "active")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID, driverID)

	reader := recinfra.NewOccupancyReader(pool)
	occ, err := reader.GetActiveRouteOccupancy(ctx, tenantID)
	require.NoError(t, err)
	require.NotEmpty(t, occ)
	found := false
	for _, o := range occ {
		if o.RouteID == routeID {
			found = true
			require.Equal(t, 20, o.VehicleCapacity)
		}
	}
	require.True(t, found)
}

func TestInsightRepository_snoozeAndGetByID(t *testing.T) {
	pool := requirePool(t)
	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "RecSnz", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	repo := recinfra.NewInsightRepository(pool)
	routeID := uuid.New()
	now := time.Now().UTC()

	ins, err := domain.NewInsight(
		tenantID, domain.InsightOversizedVehicle, domain.SeverityWarning,
		"Big bus", "Spare capacity", json.RawMessage(`{"metrics":{"spare_capacity_pct":60}}`),
		[]uuid.UUID{routeID}, now, now.Add(24*time.Hour),
	)
	require.NoError(t, err)
	require.NoError(t, repo.InsertBatch(ctx, []domain.Insight{*ins}))

	got, err := repo.GetByID(ctx, tenantID, ins.ID)
	require.NoError(t, err)
	require.Equal(t, ins.ID, got.ID)

	until := now.Add(72 * time.Hour)
	snoozed, err := repo.Snooze(ctx, tenantID, ins.ID, until, userID)
	require.NoError(t, err)
	require.NotNil(t, snoozed.SnoozeUntil)

	active, total, err := repo.ListActive(ctx, tenantID, domain.InsightFilter{Page: 1, PerPage: 10})
	require.NoError(t, err)
	require.Equal(t, int64(0), total)
	require.Empty(t, active)

	_, err = repo.GetByID(ctx, tenantID, uuid.New())
	require.ErrorIs(t, err, domain.ErrInsightNotFound)
}

func TestInsightRepository_typeRouteSnoozeFiltersActive(t *testing.T) {
	pool := requirePool(t)
	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "RecTRS", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	repo := recinfra.NewInsightRepository(pool)
	routeID := uuid.New()
	now := time.Now().UTC()

	ins, err := domain.NewInsight(
		tenantID, domain.InsightLowOccupancy, domain.SeverityInfo,
		"Low", "Summary", json.RawMessage(`{}`), []uuid.UUID{routeID}, now, now.Add(24*time.Hour),
	)
	require.NoError(t, err)
	require.NoError(t, repo.InsertBatch(ctx, []domain.Insight{*ins}))

	require.NoError(t, repo.UpsertTypeRouteSnooze(ctx, domain.TypeRouteSnooze{
		ID: uuid.New(), TenantID: tenantID, InsightType: domain.InsightLowOccupancy,
		RouteID: routeID, SnoozeUntil: now.Add(48 * time.Hour), CreatedBy: userID,
	}))

	active, total, err := repo.ListActive(ctx, tenantID, domain.InsightFilter{Page: 1, PerPage: 10})
	require.NoError(t, err)
	require.Equal(t, int64(0), total)
	require.Empty(t, active)

	snoozes, err := repo.ActiveTypeRouteSnoozes(ctx, tenantID)
	require.NoError(t, err)
	require.Len(t, snoozes, 1)
}

func TestInsightRepository_listIncludeDismissedAndFilters(t *testing.T) {
	pool := requirePool(t)
	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "RecFlt", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	repo := recinfra.NewInsightRepository(pool)
	now := time.Now().UTC()

	ins, err := domain.NewInsight(
		tenantID, domain.InsightHighCostPerKm, domain.SeverityCritical,
		"Cost", "High cost", json.RawMessage(`{}`), []uuid.UUID{uuid.New()}, now, now.Add(24*time.Hour),
	)
	require.NoError(t, err)
	require.NoError(t, repo.InsertBatch(ctx, []domain.Insight{*ins}))

	_, err = repo.Dismiss(ctx, tenantID, ins.ID, userID, "reviewed")
	require.NoError(t, err)

	typ := domain.InsightHighCostPerKm
	sev := domain.SeverityCritical
	items, total, err := repo.ListActive(ctx, tenantID, domain.InsightFilter{
		IncludeDismissed: true, InsightType: &typ, Severity: &sev, Page: 1, PerPage: 10,
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, items, 1)
	require.NotNil(t, items[0].DismissedAt)
}

func TestConsolidationReader_latestSnapshot(t *testing.T) {
	pool := requirePool(t)
	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "RecCons", testfixtures.FreshTenantCNPJ())
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("RCC"), 10, "active")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID,
		testfixtures.SeedDriver(t, pool, tenantID, userID, "active"),
	)
	snapID := uuid.New()
	_, err := pool.Exec(ctx, `
		INSERT INTO consolidation_snapshots (
			id, tenant_id, period_start, period_end, engine_version, inputs_hash, status, created_by, completed_at
		) VALUES ($1,$2,'2026-05-01','2026-05-31','3.0','hash-rec','completed',$3, now())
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

	metrics, err := recinfra.NewConsolidationReader(pool).GetLatestReliableRouteMetrics(ctx, tenantID)
	require.NoError(t, err)
	require.NotEmpty(t, metrics)
}

func TestRouteReader_withPickups(t *testing.T) {
	pool := requirePool(t)
	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "RecRte", testfixtures.FreshTenantCNPJ())
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("RRP"), 10, "active")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID,
		testfixtures.SeedDriver(t, pool, tenantID, userID, "active"),
	)
	_, err := pool.Exec(ctx, `
		INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng)
		VALUES ($1,$2,$3,1,'P1',-23.5500000,-46.6300000)
	`, uuid.New(), tenantID, routeID)
	require.NoError(t, err)

	routes, err := recinfra.NewRouteReader(pool).GetActiveRoutesWithPickups(ctx, tenantID)
	require.NoError(t, err)
	require.NotEmpty(t, routes)
}

func TestInsightRepository_insertBatchEmpty(t *testing.T) {
	pool := requirePool(t)
	repo := recinfra.NewInsightRepository(pool)
	require.NoError(t, repo.InsertBatch(context.Background(), nil))
}
