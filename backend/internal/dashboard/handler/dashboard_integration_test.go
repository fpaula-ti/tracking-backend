//go:build integration

package handler_test

import (
	"context"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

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
		dashapp.NewListPotentialSavingsSourcesUseCase(repo),
		dashapp.NewGetCnhAlertsUseCase(repo),
		dashapp.NewGetFuelEfficiencyUseCase(repo),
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

func TestDashboardIntegration_summaryAndTopRoutes(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "DashHTTP", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	assignRole(t, pool, userID, tenantID, "finance")
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("H"), 40, "active")
	driverID := testfixtures.SeedDriver(t, pool, tenantID, userID, "active")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID, driverID)
	snapID := uuid.New()
	_, err := pool.Exec(ctx, `
		INSERT INTO consolidation_snapshots (
			id, tenant_id, period_start, period_end, engine_version, inputs_hash, status, created_by, completed_at
		) VALUES ($1,$2,'2026-06-01','2026-06-30','1.0','abc','completed',$3, now())
	`, snapID, tenantID, userID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO consolidation_route_results (
			id, tenant_id, snapshot_id, route_id, useful_km, useful_km_estimated,
			fuel_cost_allocated, maintenance_cost_allocated, driver_cost_allocated, fixed_cost_allocated,
			total_cost, occupancy_pct, low_reliability_flag, metrics_extra
		) VALUES ($1,$2,$3,$4,100,false, 10,10,10,10, 40, 75, false, '{}'::jsonb)
	`, uuid.New(), tenantID, snapID, routeID)
	require.NoError(t, err)

	srv := mountDashboardServer(t, pool, tenantID, userID, "finance")
	defer srv.Close()

	sumResp, err := http.Get(srv.URL + "/api/v1/dashboard/summary?period_start=2026-06-01&period_end=2026-06-30&include_low_reliability=true")
	require.NoError(t, err)
	defer sumResp.Body.Close()
	require.Equal(t, http.StatusOK, sumResp.StatusCode)

	topResp, err := http.Get(srv.URL + "/api/v1/dashboard/top-routes-by-cost?period_start=2026-06-01&period_end=2026-06-30&limit=5")
	require.NoError(t, err)
	defer topResp.Body.Close()
	require.Equal(t, http.StatusOK, topResp.StatusCode)

	saveResp, err := http.Get(srv.URL + "/api/v1/dashboard/potential-savings-sources?period_start=2026-06-01&period_end=2026-06-30")
	require.NoError(t, err)
	defer saveResp.Body.Close()
	require.Equal(t, http.StatusOK, saveResp.StatusCode)
}

func TestDashboardIntegration_summaryInvalidPeriod(t *testing.T) {
	pool := requireSharedPool(t)
	tenantID := testfixtures.SeedTenant(t, pool, "DashBad", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	assignRole(t, pool, userID, tenantID, "finance")
	srv := mountDashboardServer(t, pool, tenantID, userID, "finance")
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/dashboard/summary?period_start=2026-06-30&period_end=2026-06-01")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
}
