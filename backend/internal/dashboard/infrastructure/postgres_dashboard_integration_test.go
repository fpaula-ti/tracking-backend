//go:build integration

package infrastructure

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	dashdomain "github.com/FlavioVilaca/tracking/internal/dashboard/domain"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

func seedExecutionMetrics(
	t *testing.T,
	pool *pgxpool.Pool,
	tenantID, driverID, vehicleID, routeID uuid.UUID,
	started time.Time,
	usefulKm float64,
	quality string,
) {
	t.Helper()
	ctx := context.Background()
	journeyID := uuid.New()
	execID := uuid.New()
	opDate := started.Format("2006-01-02")
	_, err := pool.Exec(ctx, `
		INSERT INTO driver_journeys (id, tenant_id, driver_id, operational_date, status, started_at, ended_at)
		VALUES ($1,$2,$3,$4,'closed',$5,$6)
		ON CONFLICT ON CONSTRAINT uq_driver_journeys_tenant_driver_date DO NOTHING
	`, journeyID, tenantID, driverID, opDate, started, started.Add(time.Hour))
	require.NoError(t, err)
	err = pool.QueryRow(ctx, `
		SELECT id FROM driver_journeys
		WHERE tenant_id = $1 AND driver_id = $2 AND operational_date = $3
	`, tenantID, driverID, opDate).Scan(&journeyID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO route_executions (
			id, tenant_id, journey_id, route_id, operational_date, direction,
			effective_vehicle_id, effective_driver_id, status, started_at, ended_at
		) VALUES ($1,$2,$3,$4,$5,'outbound',$6,$7,'completed',$8,$9)
	`, execID, tenantID, journeyID, routeID, started.Format("2006-01-02"), vehicleID, driverID, started, started.Add(time.Hour))
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO route_execution_gps_metrics (route_execution_id, tenant_id, useful_km, quality, algorithm_version)
		VALUES ($1,$2,$3,$4,'1.0')
	`, execID, tenantID, usefulKm, quality)
	require.NoError(t, err)
}

func TestPostgresDashboardRepository_GetExecutiveSummary(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	repo := NewPostgresDashboardRepository(pool)

	tenantID := testfixtures.SeedTenant(t, pool, "DashInfra", testfixtures.FreshTenantCNPJ())
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("D"), 40, "active")
	driverID := testfixtures.SeedDriver(t, pool, tenantID, testfixtures.SeedUser(t, pool, tenantID), "active")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, vehicleID, driverID)

	ps := time.Date(2026, 3, 15, 8, 0, 0, 0, time.UTC)
	seedExecutionMetrics(t, pool, tenantID, driverID, vehicleID, routeID, ps, 100, "good")

	summary, err := repo.GetExecutiveSummary(ctx, tenantID, time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC), false)
	require.NoError(t, err)
	require.Equal(t, 0.0, summary.TotalCost)
	require.InDelta(t, 100.0, summary.TotalKm, 0.01)
	require.InDelta(t, 100.0, summary.AvgKmPerRoute, 0.01)
	require.Nil(t, summary.ConsolidationSnapshotID)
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
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("T"), 40, "active")
	driverID := testfixtures.SeedDriver(t, pool, tenantID, testfixtures.SeedUser(t, pool, tenantID), "active")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, vehicleID, driverID)

	started := time.Date(2026, 4, 15, 8, 0, 0, 0, time.UTC)
	seedExecutionMetrics(t, pool, tenantID, driverID, vehicleID, routeID, started, 100, "good")

	routes, err := repo.GetTopRoutesByCost(ctx, tenantID, time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 4, 30, 0, 0, 0, 0, time.UTC), 5, false)
	require.NoError(t, err)
	require.Len(t, routes, 1)
	require.Equal(t, 1, routes[0].Rank)
	require.InDelta(t, 100.0, routes[0].TotalKm, 0.01)
}

func TestPostgresDashboardRepository_GetPotentialSavingsSources(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	repo := NewPostgresDashboardRepository(pool)

	tenantID := testfixtures.SeedTenant(t, pool, "DashSave", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	studyID := uuid.New()
	ps := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	pe := time.Date(2026, 5, 31, 0, 0, 0, 0, time.UTC)

	_, err := pool.Exec(ctx, `
		INSERT INTO route_optimization_studies (
			id, tenant_id, requested_by, name, arrival_deadline, status, profile_snapshot, input_snapshot, baseline_metrics, created_at
		) VALUES ($1,$2,$3,'Estudo de otimização','08:00','completed','{}'::jsonb,'{}'::jsonb,'{"distance_meters":120000}'::jsonb,'2026-05-10'::timestamptz)
	`, studyID, tenantID, userID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO route_optimization_results (
			study_id, solver_response, proposed_vehicle_count, proposed_distance_meters, proposed_duration_seconds
		) VALUES ($1, '{}'::jsonb, 2, 80000, 7200)
	`, studyID)
	require.NoError(t, err)

	page, err := repo.GetPotentialSavingsSources(ctx, tenantID, ps, pe, 25, 0)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	require.Contains(t, page.Items[0].AssumptionsRef, "route_optimization_study:")
	require.NotNil(t, page.Items[0].DeltaKm)
	require.InDelta(t, 40.0, *page.Items[0].DeltaKm, 0.01)
}

func TestPostgresDashboardRepository_GetExecutiveSummary_lowReliabilityFilter(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	repo := NewPostgresDashboardRepository(pool)

	tenantID := testfixtures.SeedTenant(t, pool, "DashLR", testfixtures.FreshTenantCNPJ())
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("L"), 40, "active")
	driverID := testfixtures.SeedDriver(t, pool, tenantID, testfixtures.SeedUser(t, pool, tenantID), "active")
	routeReliable := testfixtures.SeedPublishedRoute(t, pool, tenantID, vehicleID, driverID)
	routeLow := testfixtures.SeedPublishedRoute(t, pool, tenantID, vehicleID, driverID)

	ps := time.Date(2026, 7, 15, 8, 0, 0, 0, time.UTC)
	seedExecutionMetrics(t, pool, tenantID, driverID, vehicleID, routeReliable, ps, 40, "good")
	seedExecutionMetrics(t, pool, tenantID, driverID, vehicleID, routeLow, ps.Add(time.Minute), 100, "sparse")

	excluded, err := repo.GetExecutiveSummary(ctx, tenantID, time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 7, 31, 0, 0, 0, 0, time.UTC), false)
	require.NoError(t, err)
	require.InDelta(t, 40.0, excluded.TotalKm, 0.01)

	included, err := repo.GetExecutiveSummary(ctx, tenantID, time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 7, 31, 0, 0, 0, 0, time.UTC), true)
	require.NoError(t, err)
	require.InDelta(t, 140.0, included.TotalKm, 0.01)
}

func TestPostgresDashboardRepository_GetExecutiveSummary_zeroUsefulKm(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	repo := NewPostgresDashboardRepository(pool)

	tenantID := testfixtures.SeedTenant(t, pool, "DashZeroKm", testfixtures.FreshTenantCNPJ())
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("Z"), 40, "active")
	driverID := testfixtures.SeedDriver(t, pool, tenantID, testfixtures.SeedUser(t, pool, tenantID), "active")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, vehicleID, driverID)

	seedExecutionMetrics(t, pool, tenantID, driverID, vehicleID, routeID, time.Date(2026, 8, 15, 8, 0, 0, 0, time.UTC), 0, "good")

	summary, err := repo.GetExecutiveSummary(ctx, tenantID, time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC), false)
	require.NoError(t, err)
	require.Equal(t, 0.0, summary.TotalKm)
	require.Equal(t, 0.0, summary.AvgKmPerRoute)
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
	require.Equal(t, 0.0, summary.TotalKm)
	require.Nil(t, summary.ConsolidationSnapshotID)
}

func TestPostgresDashboardRepository_GetTopRoutesByCost_multipleRoutes(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	repo := NewPostgresDashboardRepository(pool)

	tenantID := testfixtures.SeedTenant(t, pool, "DashMulti", testfixtures.FreshTenantCNPJ())
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("M"), 40, "active")
	driverID := testfixtures.SeedDriver(t, pool, tenantID, testfixtures.SeedUser(t, pool, tenantID), "active")
	routeCheap := testfixtures.SeedPublishedRoute(t, pool, tenantID, vehicleID, driverID)
	routeExpensive := testfixtures.SeedPublishedRoute(t, pool, tenantID, vehicleID, driverID)

	started := time.Date(2026, 9, 15, 8, 0, 0, 0, time.UTC)
	seedExecutionMetrics(t, pool, tenantID, driverID, vehicleID, routeCheap, started, 50, "good")
	seedExecutionMetrics(t, pool, tenantID, driverID, vehicleID, routeExpensive, started.Add(2*time.Hour), 200, "good")

	routes, err := repo.GetTopRoutesByCost(ctx, tenantID, time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC), 5, false)
	require.NoError(t, err)
	require.Len(t, routes, 2)
	require.Equal(t, 1, routes[0].Rank)
	require.InDelta(t, 200.0, routes[0].TotalKm, 0.01)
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
	ps2 := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	pe2 := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)

	insertStudy := func(name string, day int) uuid.UUID {
		t.Helper()
		studyID := uuid.New()
		_, err := pool.Exec(ctx, `
			INSERT INTO route_optimization_studies (
				id, tenant_id, requested_by, name, arrival_deadline, status, profile_snapshot, input_snapshot, baseline_metrics, created_at
			) VALUES ($1,$2,$3,$4,'08:00','completed','{}'::jsonb,'{}'::jsonb,'{"distance_meters":20000}'::jsonb,$5::timestamptz)
		`, studyID, tenantID, userID, name,
			time.Date(2026, 10, day, 12, 0, 0, 0, time.UTC).Format(time.RFC3339))
		require.NoError(t, err)
		_, err = pool.Exec(ctx, `
			INSERT INTO route_optimization_results (
				study_id, solver_response, proposed_vehicle_count, proposed_distance_meters, proposed_duration_seconds
			) VALUES ($1, '{}'::jsonb, 1, 10000, 600)
		`, studyID)
		require.NoError(t, err)
		return studyID
	}
	insertStudy("Estudo A", 5)
	insertStudy("Estudo B", 15)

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
