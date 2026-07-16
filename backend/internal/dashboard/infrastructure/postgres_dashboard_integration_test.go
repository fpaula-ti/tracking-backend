//go:build integration

package infrastructure

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	dashdomain "github.com/FlavioVilaca/tracking/internal/dashboard/domain"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

func TestPostgresDashboardRepository_GetExecutiveSummary(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	repo := NewPostgresDashboardRepository(pool)

	tenantID := testfixtures.SeedTenant(t, pool, "DashInfra", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("D"), 40, "active")
	driverID := testfixtures.SeedDriver(t, pool, tenantID, userID, "active")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID, driverID)

	snapID := uuid.New()
	ps := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	pe := time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC)
	_, err := pool.Exec(ctx, `
		INSERT INTO consolidation_snapshots (
			id, tenant_id, period_start, period_end, engine_version, inputs_hash, status, created_by, completed_at
		) VALUES ($1,$2,$3::date,$4::date,'1.0','abc','completed',$5, now())
	`, snapID, tenantID, ps, pe, userID)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO consolidation_route_results (
			id, tenant_id, snapshot_id, route_id, useful_km, useful_km_estimated,
			fuel_cost_allocated, maintenance_cost_allocated, driver_cost_allocated, fixed_cost_allocated,
			total_cost, occupancy_pct, low_reliability_flag, metrics_extra
		) VALUES ($1,$2,$3,$4,100,false, 10,10,10,10, 40, 80.00, false, '{}'::jsonb)
	`, uuid.New(), tenantID, snapID, routeID)
	require.NoError(t, err)

	summary, err := repo.GetExecutiveSummary(ctx, tenantID, ps, pe, false)
	require.NoError(t, err)
	require.InDelta(t, 40.0, summary.TotalCost, 0.01)
	require.InDelta(t, 0.4, summary.AvgCostPerKm, 0.01)
	require.NotNil(t, summary.FleetAvgOccupancyPct)
	require.InDelta(t, 80.0, *summary.FleetAvgOccupancyPct, 0.01)
	require.NotNil(t, summary.ConsolidationSnapshotID)
	require.Equal(t, snapID, *summary.ConsolidationSnapshotID)
	require.Equal(t, dashdomain.CurrencyBRL, summary.Currency)
}

func TestPostgresDashboardRepository_GetRecommendationCounts(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	repo := NewPostgresDashboardRepository(pool)
	tenantID := testfixtures.SeedTenant(t, pool, "DashRec", testfixtures.FreshTenantCNPJ())

	_, err := pool.Exec(ctx, `
		INSERT INTO recommendation_insights (
			id, tenant_id, insight_type, severity, title, summary, context,
			related_route_ids, valid_from, valid_until, batch_job_id
		) VALUES ($1,$2,'low_occupancy','warning','t','s','{}',$3::uuid[], now(), now() + interval '1 day', 'job')
	`, uuid.New(), tenantID, []uuid.UUID{uuid.New()})
	require.NoError(t, err)

	counts, err := repo.GetRecommendationCounts(ctx, tenantID)
	require.NoError(t, err)
	require.GreaterOrEqual(t, counts.OpenBySeverity["warning"], 1)
}

func TestPostgresDashboardRepository_GetTopRoutesByCost(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	repo := NewPostgresDashboardRepository(pool)

	tenantID := testfixtures.SeedTenant(t, pool, "DashTop", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("T"), 40, "active")
	driverID := testfixtures.SeedDriver(t, pool, tenantID, userID, "active")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID, driverID)

	snapID := uuid.New()
	ps := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	pe := time.Date(2026, 4, 30, 0, 0, 0, 0, time.UTC)
	_, err := pool.Exec(ctx, `
		INSERT INTO consolidation_snapshots (
			id, tenant_id, period_start, period_end, engine_version, inputs_hash, status, created_by, completed_at
		) VALUES ($1,$2,$3::date,$4::date,'1.0','abc','completed',$5, now())
	`, snapID, tenantID, ps, pe, userID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO consolidation_route_results (
			id, tenant_id, snapshot_id, route_id, useful_km, useful_km_estimated,
			fuel_cost_allocated, maintenance_cost_allocated, driver_cost_allocated, fixed_cost_allocated,
			total_cost, low_reliability_flag, metrics_extra
		) VALUES ($1,$2,$3,$4,50,false, 5,5,5,5, 100, false, '{}'::jsonb)
	`, uuid.New(), tenantID, snapID, routeID)
	require.NoError(t, err)

	routes, err := repo.GetTopRoutesByCost(ctx, tenantID, ps, pe, 5, false)
	require.NoError(t, err)
	require.Len(t, routes, 1)
	require.Equal(t, 1, routes[0].Rank)
	require.InDelta(t, 100.0, routes[0].TotalCost, 0.01)
}

func TestPostgresDashboardRepository_GetPotentialSavingsSources(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	repo := NewPostgresDashboardRepository(pool)

	tenantID := testfixtures.SeedTenant(t, pool, "DashSave", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	simID := uuid.New()
	ps := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	pe := time.Date(2026, 5, 31, 0, 0, 0, 0, time.UTC)

	_, err := pool.Exec(ctx, `
		INSERT INTO route_simulations (
			id, tenant_id, client_id, name, simulation_type, input_route_ids, status, algorithm_version, created_by, created_at
		) VALUES ($1,$2,$3,'Merge test','merge',$4::uuid[],'proposed','1.0.0',$5, '2026-05-10'::timestamptz)
	`, simID, tenantID, clientID, []uuid.UUID{uuid.New()}, userID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO route_simulation_results (
			id, tenant_id, simulation_id, estimated_savings, proposed_routes, disclaimers
		) VALUES ($1,$2,$3, 5000, '[]'::jsonb, '["estimativa"]'::jsonb)
	`, uuid.New(), tenantID, simID)
	require.NoError(t, err)

	page, err := repo.GetPotentialSavingsSources(ctx, tenantID, ps, pe, 25, 0)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	require.Contains(t, page.Items[0].AssumptionsRef, "simulation:")
	require.InDelta(t, 5000.0, page.Items[0].EstimatedSavingsAmount, 0.01)
}

func TestPostgresDashboardRepository_GetExecutiveSummary_lowReliabilityFilter(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	repo := NewPostgresDashboardRepository(pool)

	tenantID := testfixtures.SeedTenant(t, pool, "DashLR", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("L"), 40, "active")
	driverID := testfixtures.SeedDriver(t, pool, tenantID, userID, "active")
	routeReliable := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID, driverID)
	routeLow := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID, driverID)

	snapID := uuid.New()
	ps := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	pe := time.Date(2026, 7, 31, 0, 0, 0, 0, time.UTC)
	_, err := pool.Exec(ctx, `
		INSERT INTO consolidation_snapshots (
			id, tenant_id, period_start, period_end, engine_version, inputs_hash, status, created_by, completed_at
		) VALUES ($1,$2,$3::date,$4::date,'1.0','abc','completed',$5, now())
	`, snapID, tenantID, ps, pe, userID)
	require.NoError(t, err)

	insertResult := func(routeID uuid.UUID, totalCost float64, lowRel bool) {
		t.Helper()
		_, err := pool.Exec(ctx, `
			INSERT INTO consolidation_route_results (
				id, tenant_id, snapshot_id, route_id, useful_km, useful_km_estimated,
				fuel_cost_allocated, maintenance_cost_allocated, driver_cost_allocated, fixed_cost_allocated,
				total_cost, occupancy_pct, low_reliability_flag, metrics_extra
			) VALUES ($1,$2,$3,$4,100,false, 10,10,10,10, $5, 50, $6, '{}'::jsonb)
		`, uuid.New(), tenantID, snapID, routeID, totalCost, lowRel)
		require.NoError(t, err)
	}
	insertResult(routeReliable, 40, false)
	insertResult(routeLow, 100, true)

	excluded, err := repo.GetExecutiveSummary(ctx, tenantID, ps, pe, false)
	require.NoError(t, err)
	require.InDelta(t, 40.0, excluded.TotalCost, 0.01)

	included, err := repo.GetExecutiveSummary(ctx, tenantID, ps, pe, true)
	require.NoError(t, err)
	require.InDelta(t, 140.0, included.TotalCost, 0.01)
}

func TestPostgresDashboardRepository_GetExecutiveSummary_zeroUsefulKm(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	repo := NewPostgresDashboardRepository(pool)

	tenantID := testfixtures.SeedTenant(t, pool, "DashZeroKm", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("Z"), 40, "active")
	driverID := testfixtures.SeedDriver(t, pool, tenantID, userID, "active")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID, driverID)

	snapID := uuid.New()
	ps := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	pe := time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC)
	_, err := pool.Exec(ctx, `
		INSERT INTO consolidation_snapshots (
			id, tenant_id, period_start, period_end, engine_version, inputs_hash, status, created_by, completed_at
		) VALUES ($1,$2,$3::date,$4::date,'1.0','abc','completed',$5, now())
	`, snapID, tenantID, ps, pe, userID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO consolidation_route_results (
			id, tenant_id, snapshot_id, route_id, useful_km, useful_km_estimated,
			fuel_cost_allocated, maintenance_cost_allocated, driver_cost_allocated, fixed_cost_allocated,
			total_cost, low_reliability_flag, metrics_extra
		) VALUES ($1,$2,$3,$4,0,false, 5,5,5,5, 25, false, '{}'::jsonb)
	`, uuid.New(), tenantID, snapID, routeID)
	require.NoError(t, err)

	summary, err := repo.GetExecutiveSummary(ctx, tenantID, ps, pe, false)
	require.NoError(t, err)
	require.InDelta(t, 25.0, summary.TotalCost, 0.01)
	require.Equal(t, 0.0, summary.AvgCostPerKm)
}

func TestPostgresDashboardRepository_GetExecutiveSummary_emptyPeriod(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	repo := NewPostgresDashboardRepository(pool)
	tenantID := testfixtures.SeedTenant(t, pool, "DashEmpty", testfixtures.FreshTenantCNPJ())

	ps := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	pe := time.Date(2020, 1, 31, 0, 0, 0, 0, time.UTC)
	summary, err := repo.GetExecutiveSummary(ctx, tenantID, ps, pe, false)
	require.NoError(t, err)
	require.Equal(t, 0.0, summary.TotalCost)
	require.Nil(t, summary.ConsolidationSnapshotID)
}

func TestPostgresDashboardRepository_GetTopRoutesByCost_multipleRoutes(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	repo := NewPostgresDashboardRepository(pool)

	tenantID := testfixtures.SeedTenant(t, pool, "DashMulti", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("M"), 40, "active")
	driverID := testfixtures.SeedDriver(t, pool, tenantID, userID, "active")
	routeCheap := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID, driverID)
	routeExpensive := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID, driverID)

	snapID := uuid.New()
	ps := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	pe := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	_, err := pool.Exec(ctx, `
		INSERT INTO consolidation_snapshots (
			id, tenant_id, period_start, period_end, engine_version, inputs_hash, status, created_by, completed_at
		) VALUES ($1,$2,$3::date,$4::date,'1.0','abc','completed',$5, now())
	`, snapID, tenantID, ps, pe, userID)
	require.NoError(t, err)

	for routeID, cost := range map[uuid.UUID]float64{routeCheap: 50, routeExpensive: 200} {
		_, err = pool.Exec(ctx, `
			INSERT INTO consolidation_route_results (
				id, tenant_id, snapshot_id, route_id, useful_km, useful_km_estimated,
				fuel_cost_allocated, maintenance_cost_allocated, driver_cost_allocated, fixed_cost_allocated,
				total_cost, low_reliability_flag, metrics_extra
			) VALUES ($1,$2,$3,$4,10,false, 1,1,1,1, $5, false, '{}'::jsonb)
		`, uuid.New(), tenantID, snapID, routeID, cost)
		require.NoError(t, err)
	}

	routes, err := repo.GetTopRoutesByCost(ctx, tenantID, ps, pe, 5, false)
	require.NoError(t, err)
	require.Len(t, routes, 2)
	require.Equal(t, 1, routes[0].Rank)
	require.InDelta(t, 200.0, routes[0].TotalCost, 0.01)
	require.Equal(t, 2, routes[1].Rank)
}

func TestPostgresDashboardRepository_GetRecommendationCounts_multipleSeverities(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	repo := NewPostgresDashboardRepository(pool)
	tenantID := testfixtures.SeedTenant(t, pool, "DashSev", testfixtures.FreshTenantCNPJ())

	for _, sev := range []string{"warning", "critical"} {
		_, err := pool.Exec(ctx, `
			INSERT INTO recommendation_insights (
				id, tenant_id, insight_type, severity, title, summary, context,
				related_route_ids, valid_from, valid_until, batch_job_id
			) VALUES ($1,$2,'low_occupancy',$3,'t','s','{}',$4::uuid[], now(), now() + interval '1 day', 'job')
		`, uuid.New(), tenantID, sev, []uuid.UUID{uuid.New()})
		require.NoError(t, err)
	}

	counts, err := repo.GetRecommendationCounts(ctx, tenantID)
	require.NoError(t, err)
	require.GreaterOrEqual(t, counts.OpenBySeverity["warning"], 1)
	require.GreaterOrEqual(t, counts.OpenBySeverity["critical"], 1)
}

func TestPostgresDashboardRepository_GetPotentialSavingsSources_emptyAndPaginated(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	repo := NewPostgresDashboardRepository(pool)

	tenantID := testfixtures.SeedTenant(t, pool, "DashPag", testfixtures.FreshTenantCNPJ())
	ps := time.Date(2019, 1, 1, 0, 0, 0, 0, time.UTC)
	pe := time.Date(2019, 1, 31, 0, 0, 0, 0, time.UTC)

	empty, err := repo.GetPotentialSavingsSources(ctx, tenantID, ps, pe, 25, 0)
	require.NoError(t, err)
	require.Empty(t, empty.Items)
	require.Equal(t, int64(0), empty.Pagination.Total)
	require.Equal(t, 1, empty.Pagination.TotalPages)

	userID := testfixtures.SeedUser(t, pool, tenantID)
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	ps2 := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	pe2 := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)

	insertSim := func(name string, day int) uuid.UUID {
		t.Helper()
		simID := uuid.New()
		_, err := pool.Exec(ctx, `
			INSERT INTO route_simulations (
				id, tenant_id, client_id, name, simulation_type, input_route_ids, status, algorithm_version, created_by, created_at
			) VALUES ($1,$2,$3,$4,'merge',$5::uuid[],'proposed','1.0.0',$6, $7::timestamptz)
		`, simID, tenantID, clientID, name, []uuid.UUID{uuid.New()}, userID,
			time.Date(2026, 10, day, 12, 0, 0, 0, time.UTC).Format(time.RFC3339))
		require.NoError(t, err)
		_, err = pool.Exec(ctx, `
			INSERT INTO route_simulation_results (
				id, tenant_id, simulation_id, estimated_savings, proposed_routes, disclaimers
			) VALUES ($1,$2,$3, 1000, '[]'::jsonb, '[]'::jsonb)
		`, uuid.New(), tenantID, simID)
		require.NoError(t, err)
		return simID
	}
	insertSim("Sim A", 5)
	insertSim("Sim B", 15)

	page1, err := repo.GetPotentialSavingsSources(ctx, tenantID, ps2, pe2, 1, 0)
	require.NoError(t, err)
	require.Len(t, page1.Items, 1)
	require.Equal(t, 1, page1.Pagination.Page)
	require.Equal(t, int64(2), page1.Pagination.Total)
	require.Equal(t, 2, page1.Pagination.TotalPages)

	page2, err := repo.GetPotentialSavingsSources(ctx, tenantID, ps2, pe2, 1, 1)
	require.NoError(t, err)
	require.Len(t, page2.Items, 1)
	require.Equal(t, 2, page2.Pagination.Page)
}
