//go:build integration

package handler_test

import (
	"context"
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

	dashapp "github.com/FlavioVilaca/tracking/internal/dashboard/application"
	dashhandler "github.com/FlavioVilaca/tracking/internal/dashboard/handler"
	dashinfra "github.com/FlavioVilaca/tracking/internal/dashboard/infrastructure"
	identityinfra "github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
	platformintegrationtest "github.com/FlavioVilaca/tracking/internal/platform/integrationtest"
	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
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
		log.Printf("skipping dashboard handler integration tests: %v", err)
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

func assignRole(t *testing.T, pool *pgxpool.Pool, userID, tenantID uuid.UUID, roleName string) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO user_roles (user_id, role_id, tenant_id)
		SELECT $1, r.id, $2 FROM roles r WHERE r.name = $3
		ON CONFLICT (user_id, role_id, tenant_id) DO NOTHING
	`, userID, tenantID, roleName)
	require.NoError(t, err)
}

func mountDashboardServer(t *testing.T, pool *pgxpool.Pool, tenantID, userID uuid.UUID, role string) *httptest.Server {
	t.Helper()
	ctx := context.Background()
	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	require.NoError(t, permCache.Load(ctx))

	repo := dashinfra.NewPostgresDashboardRepository(pool)
	h := dashhandler.New(
		dashapp.NewGetSummaryUseCase(repo),
		dashapp.NewGetTopRoutesUseCase(repo),
		dashapp.NewGetRecommendationsSnapshotUseCase(repo),
		dashapp.NewGetFuelEfficiencyUseCase(repo),
		dashapp.NewListPotentialSavingsSourcesUseCase(repo),
	)

	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c := platformmw.WithTenantID(r.Context(), tenantID)
			c = platformmw.WithUserID(c, userID)
			c = platformmw.WithUserRole(c, role)
			next.ServeHTTP(w, r.WithContext(c))
		})
	})
	r.With(platformmw.RequireTenantScope, platformmw.RequirePermission("dashboard.read", permCache)).
		Mount("/api/v1/dashboard", h.Routes())
	return httptest.NewServer(r)
}

func TestDashboardIntegration_viewerCanRead(t *testing.T) {
	pool := requireSharedPool(t)
	tenantID := testfixtures.SeedTenant(t, pool, "DashViewer", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	assignRole(t, pool, userID, tenantID, "viewer")
	srv := mountDashboardServer(t, pool, tenantID, userID, "viewer")
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/dashboard/recommendations-snapshot")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestDashboardIntegration_operationsForbidden(t *testing.T) {
	pool := requireSharedPool(t)
	tenantID := testfixtures.SeedTenant(t, pool, "DashOps", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	assignRole(t, pool, userID, tenantID, "operations")
	srv := mountDashboardServer(t, pool, tenantID, userID, "operations")
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/dashboard/recommendations-snapshot")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func TestDashboardIntegration_fuelEfficiencyAndSavings(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "DashHTTP", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	assignRole(t, pool, userID, tenantID, "viewer")
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("H"), 40, "active")
	driverID := testfixtures.SeedDriver(t, pool, tenantID, userID, "active")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, vehicleID, driverID)
	started := time.Date(2026, 6, 15, 8, 0, 0, 0, time.UTC)
	journeyID := uuid.New()
	execID := uuid.New()
	_, err := pool.Exec(ctx, `
		INSERT INTO driver_journeys (id, tenant_id, driver_id, operational_date, status, started_at, ended_at)
		VALUES ($1,$2,$3,$4,'closed',$5,$6)
	`, journeyID, tenantID, driverID, started.Format("2006-01-02"), started, started.Add(time.Hour))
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
		VALUES ($1,$2,100,'good','1.0')
	`, execID, tenantID)
	require.NoError(t, err)

	srv := mountDashboardServer(t, pool, tenantID, userID, "viewer")
	defer srv.Close()

	fuelResp, err := http.Get(srv.URL + "/api/v1/dashboard/route-km-deviation?period_start=2026-06-01&period_end=2026-06-30&include_low_reliability=true")
	require.NoError(t, err)
	defer fuelResp.Body.Close()
	require.Equal(t, http.StatusOK, fuelResp.StatusCode)

	saveResp, err := http.Get(srv.URL + "/api/v1/dashboard/potential-savings-sources?period_start=2026-06-01&period_end=2026-06-30")
	require.NoError(t, err)
	defer saveResp.Body.Close()
	require.Equal(t, http.StatusOK, saveResp.StatusCode)

	summaryResp, err := http.Get(srv.URL + "/api/v1/dashboard/summary?period_start=2026-06-01&period_end=2026-06-30")
	require.NoError(t, err)
	defer summaryResp.Body.Close()
	require.Equal(t, http.StatusOK, summaryResp.StatusCode)

	topResp, err := http.Get(srv.URL + "/api/v1/dashboard/top-routes-by-km?period_start=2026-06-01&period_end=2026-06-30")
	require.NoError(t, err)
	defer topResp.Body.Close()
	require.Equal(t, http.StatusOK, topResp.StatusCode)
}

func TestDashboardIntegration_fuelEfficiencyInvalidPeriod(t *testing.T) {
	pool := requireSharedPool(t)
	tenantID := testfixtures.SeedTenant(t, pool, "DashBad", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	assignRole(t, pool, userID, tenantID, "viewer")
	srv := mountDashboardServer(t, pool, tenantID, userID, "viewer")
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/dashboard/route-km-deviation?period_start=2026-06-30&period_end=2026-06-01")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
}
