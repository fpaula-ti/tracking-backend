//go:build integration

package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	identityinfra "github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
	recapp "github.com/FlavioVilaca/tracking/internal/recommendation/application"
	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
	rechandler "github.com/FlavioVilaca/tracking/internal/recommendation/handler"
	recinfra "github.com/FlavioVilaca/tracking/internal/recommendation/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

type recommendationTestServer struct {
	URL      string
	TenantID uuid.UUID
	UserID   uuid.UUID
	close    func()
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

func mountRecommendationServer(t *testing.T, pool *pgxpool.Pool, tenantID, userID uuid.UUID, role string) recommendationTestServer {
	t.Helper()
	ctx := context.Background()
	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	require.NoError(t, permCache.Load(ctx))

	clock := recinfra.NewClock()
	repo := recinfra.NewInsightRepository(pool)
	genUC := recapp.NewGenerateInsightsUseCase(
		recinfra.NewConsolidationReader(pool),
		recinfra.NewOccupancyReader(pool),
		recinfra.NewRouteReader(pool),
		repo,
		recinfra.NewTenantLister(pool),
		domain.DefaultThresholds(),
		clock,
	)
	h := rechandler.New(
		recapp.NewListInsightsUseCase(repo),
		recapp.NewGetInsightUseCase(repo),
		recapp.NewDismissInsightUseCase(repo),
		recapp.NewSnoozeInsightUseCase(repo, clock),
		recapp.NewUpsertTypeRouteSnoozeUseCase(repo, clock),
		genUC,
		permCache,
	)

	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c := middleware.WithTenantID(r.Context(), tenantID)
			c = middleware.WithUserID(c, userID)
			c = middleware.WithUserRole(c, role)
			next.ServeHTTP(w, r.WithContext(c))
		})
	})
	r.Use(middleware.RequireTenantScope)
	r.Mount("/api/v1/recommendations", h.Routes())
	r.Mount("/api/v1/internal/recommendations", h.InternalRoutes())
	srv := httptest.NewServer(r)
	return recommendationTestServer{URL: srv.URL, TenantID: tenantID, UserID: userID, close: srv.Close}
}

func seedInsight(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID) uuid.UUID {
	t.Helper()
	repo := recinfra.NewInsightRepository(pool)
	now := time.Now().UTC()
	ins, err := domain.NewInsight(
		tenantID, domain.InsightLowOccupancy, domain.SeverityWarning,
		"Test insight", "Summary for route R-99",
		json.RawMessage(`{"metrics":{"occupancy_pct":15}}`),
		[]uuid.UUID{uuid.New()}, now, now.Add(24*time.Hour),
	)
	require.NoError(t, err)
	require.NoError(t, repo.InsertBatch(context.Background(), []domain.Insight{*ins}))
	return ins.ID
}

func TestRecommendationE2E_listAndDismiss(t *testing.T) {
	pool := requireSharedPool(t)
	tenantID := testfixtures.SeedTenant(t, pool, "RecE2E", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	assignRole(t, pool, userID, tenantID, "route_manager")
	srv := mountRecommendationServer(t, pool, tenantID, userID, "route_manager")
	defer srv.close()

	insID := seedInsight(t, pool, tenantID)

	resp, err := http.Get(srv.URL + "/api/v1/recommendations")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	resp2, err := http.Post(srv.URL+fmt.Sprintf("/api/v1/recommendations/%s/dismiss", insID), "application/json", bytes.NewReader([]byte(`{}`)))
	require.NoError(t, err)
	defer resp2.Body.Close()
	require.Equal(t, http.StatusOK, resp2.StatusCode)

	resp3, err := http.Get(srv.URL + "/api/v1/recommendations")
	require.NoError(t, err)
	defer resp3.Body.Close()
	body, _ := io.ReadAll(resp3.Body)
	var parsed map[string]any
	require.NoError(t, json.Unmarshal(body, &parsed))
	data, _ := parsed["data"].([]any)
	require.Empty(t, data)
}

func TestRecommendationE2E_operationsRoleForbidden(t *testing.T) {
	pool := requireSharedPool(t)
	tenantID := testfixtures.SeedTenant(t, pool, "Rec403", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	assignRole(t, pool, userID, tenantID, "operations")
	srv := mountRecommendationServer(t, pool, tenantID, userID, "operations")
	defer srv.close()

	resp, err := http.Get(srv.URL + "/api/v1/recommendations")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func TestRecommendationE2E_runGeneration(t *testing.T) {
	pool := requireSharedPool(t)
	tenantID := testfixtures.SeedTenant(t, pool, "RecGen", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	assignRole(t, pool, userID, tenantID, "tenant_admin")
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("RG"), 20, "active")
	driverID := testfixtures.SeedDriver(t, pool, tenantID, userID, "active")
	testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID, driverID)

	srv := mountRecommendationServer(t, pool, tenantID, userID, "tenant_admin")
	defer srv.close()

	resp, err := http.Post(srv.URL+"/api/v1/internal/recommendations/run-generation", "application/json", nil)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestRecommendationE2E_tenantIsolation(t *testing.T) {
	pool := requireSharedPool(t)
	tenantA := testfixtures.SeedTenant(t, pool, "RecA", testfixtures.FreshTenantCNPJ())
	tenantB := testfixtures.SeedTenant(t, pool, "RecB", testfixtures.FreshTenantCNPJ())
	userB := testfixtures.SeedUser(t, pool, tenantB)
	assignRole(t, pool, userB, tenantB, "finance")
	insA := seedInsight(t, pool, tenantA)

	srv := mountRecommendationServer(t, pool, tenantB, userB, "finance")
	defer srv.close()

	resp, err := http.Get(srv.URL + fmt.Sprintf("/api/v1/recommendations/%s", insA))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestRecommendationE2E_getAndSnooze(t *testing.T) {
	pool := requireSharedPool(t)
	tenantID := testfixtures.SeedTenant(t, pool, "RecGet", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	assignRole(t, pool, userID, tenantID, "finance")
	srv := mountRecommendationServer(t, pool, tenantID, userID, "finance")
	defer srv.close()

	insID := seedInsight(t, pool, tenantID)

	resp, err := http.Get(srv.URL + fmt.Sprintf("/api/v1/recommendations/%s", insID))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	until := time.Now().UTC().Add(48 * time.Hour).Format(time.RFC3339)
	body := fmt.Sprintf(`{"data":{"type":"recommendation_snooze","attributes":{"snooze_until":"%s"}}}`, until)
	resp2, err := http.Post(
		srv.URL+fmt.Sprintf("/api/v1/recommendations/%s/snooze", insID),
		"application/json",
		bytes.NewReader([]byte(body)),
	)
	require.NoError(t, err)
	defer resp2.Body.Close()
	require.Equal(t, http.StatusOK, resp2.StatusCode)

	resp3, err := http.Get(srv.URL + "/api/v1/recommendations")
	require.NoError(t, err)
	defer resp3.Body.Close()
	listBody, _ := io.ReadAll(resp3.Body)
	var parsed map[string]any
	require.NoError(t, json.Unmarshal(listBody, &parsed))
	data, _ := parsed["data"].([]any)
	require.Empty(t, data)
}

func TestRecommendationE2E_typeRouteSnooze(t *testing.T) {
	pool := requireSharedPool(t)
	tenantID := testfixtures.SeedTenant(t, pool, "RecTypeSnz", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	assignRole(t, pool, userID, tenantID, "route_manager")
	routeID := uuid.New()
	now := time.Now().UTC()
	repo := recinfra.NewInsightRepository(pool)
	ins, err := domain.NewInsight(
		tenantID, domain.InsightLowOccupancy, domain.SeverityWarning,
		"Type snooze", "Summary", json.RawMessage(`{}`), []uuid.UUID{routeID}, now, now.Add(24*time.Hour),
	)
	require.NoError(t, err)
	require.NoError(t, repo.InsertBatch(context.Background(), []domain.Insight{*ins}))

	srv := mountRecommendationServer(t, pool, tenantID, userID, "route_manager")
	defer srv.close()

	until := time.Now().UTC().Add(72 * time.Hour).Format(time.RFC3339)
	payload := fmt.Sprintf(`{"data":{"type":"recommendation_type_route_snooze","attributes":{"insight_type":"low_occupancy","route_id":"%s","snooze_until":"%s"}}}`, routeID, until)
	resp, err := http.Post(srv.URL+"/api/v1/recommendations/snoozes", "application/json", bytes.NewReader([]byte(payload)))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	resp2, err := http.Get(srv.URL + "/api/v1/recommendations")
	require.NoError(t, err)
	defer resp2.Body.Close()
	listBody, _ := io.ReadAll(resp2.Body)
	var parsed map[string]any
	require.NoError(t, json.Unmarshal(listBody, &parsed))
	data, _ := parsed["data"].([]any)
	require.Empty(t, data)
}
