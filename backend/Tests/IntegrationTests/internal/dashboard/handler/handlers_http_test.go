package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	dashapp "github.com/FlavioVilaca/tracking/internal/dashboard/application"
	dashdomain "github.com/FlavioVilaca/tracking/internal/dashboard/domain"
	dashhandler "github.com/FlavioVilaca/tracking/internal/dashboard/handler"
	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

type stubDashboardRepo struct {
	summary         dashdomain.ExecutiveSummary
	topRoutes       []dashdomain.RouteRanking
	recommendations dashdomain.RecommendationCounts
	savingsPage     dashdomain.SavingsSourcesPage
	fuel            dashdomain.FuelEfficiencySnapshot
	recErr          error
	summaryErr      error
	topErr          error
	fuelErr         error
	savingsErr      error
}

func (s *stubDashboardRepo) GetExecutiveSummary(_ context.Context, _ uuid.UUID, _, _ time.Time, _ bool) (dashdomain.ExecutiveSummary, error) {
	if s.summaryErr != nil {
		return dashdomain.ExecutiveSummary{}, s.summaryErr
	}
	return s.summary, nil
}
func (s *stubDashboardRepo) GetTopRoutesByCost(context.Context, uuid.UUID, time.Time, time.Time, int, bool) ([]dashdomain.RouteRanking, error) {
	if s.topErr != nil {
		return nil, s.topErr
	}
	return s.topRoutes, nil
}
func (s *stubDashboardRepo) GetRecommendationCounts(_ context.Context, _ uuid.UUID) (dashdomain.RecommendationCounts, error) {
	if s.recErr != nil {
		return dashdomain.RecommendationCounts{}, s.recErr
	}
	return s.recommendations, nil
}
func (s *stubDashboardRepo) GetPotentialSavingsSources(context.Context, uuid.UUID, time.Time, time.Time, int, int) (dashdomain.SavingsSourcesPage, error) {
	if s.savingsErr != nil {
		return dashdomain.SavingsSourcesPage{}, s.savingsErr
	}
	return s.savingsPage, nil
}
func (s *stubDashboardRepo) GetFuelEfficiency(_ context.Context, _ uuid.UUID, _, _ time.Time, _ int, _ bool) (dashdomain.FuelEfficiencySnapshot, error) {
	if s.fuelErr != nil {
		return dashdomain.FuelEfficiencySnapshot{}, s.fuelErr
	}
	return s.fuel, nil
}

func tenantMW(tenantID uuid.UUID) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := platformmw.WithTenantID(r.Context(), tenantID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func newTestRouter(h *dashhandler.Handler) http.Handler {
	r := chi.NewRouter()
	r.Use(tenantMW(uuid.New()))
	r.Mount("/dashboard", h.Routes())
	return r
}

func newTestHandler(repo *stubDashboardRepo) *dashhandler.Handler {
	return dashhandler.New(
		dashapp.NewGetSummaryUseCase(repo),
		dashapp.NewGetTopRoutesUseCase(repo),
		dashapp.NewGetRecommendationsSnapshotUseCase(repo),
		dashapp.NewGetFuelEfficiencyUseCase(repo),
		dashapp.NewListPotentialSavingsSourcesUseCase(repo),
	)
}

func TestDashboardHandler_Unconfigured(t *testing.T) {
	t.Parallel()
	h := dashhandler.New(nil, nil, nil, nil, nil)
	r := newTestRouter(h)
	for _, path := range []string{
		"/dashboard/recommendations-snapshot",
		"/dashboard/summary?period_start=2026-01-01&period_end=2026-01-31",
		"/dashboard/top-routes-by-km?period_start=2026-01-01&period_end=2026-01-31",
		"/dashboard/route-km-deviation?period_start=2026-01-01&period_end=2026-01-31",
		"/dashboard/potential-savings-sources?period_start=2026-01-01&period_end=2026-01-31",
	} {
		rr := httptest.NewRecorder()
		r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, http.StatusInternalServerError, rr.Code, path)
	}
}

func TestDashboardHandler_RecommendationsSnapshot_ok(t *testing.T) {
	t.Parallel()
	repo := &stubDashboardRepo{recommendations: dashdomain.RecommendationCounts{OpenBySeverity: map[string]int{"high": 2}}}
	h := newTestHandler(repo)
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/recommendations-snapshot", nil))
	require.Equal(t, http.StatusOK, rr.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
}

func TestDashboardHandler_RecommendationsSnapshot_repoError(t *testing.T) {
	t.Parallel()
	repo := &stubDashboardRepo{recErr: errors.New("db down")}
	h := newTestHandler(repo)
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/recommendations-snapshot", nil))
	require.Equal(t, http.StatusInternalServerError, rr.Code)
}

func TestDashboardHandler_Summary_missingPeriod(t *testing.T) {
	t.Parallel()
	h := newTestHandler(&stubDashboardRepo{})
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/summary", nil))
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestDashboardHandler_Summary_ok(t *testing.T) {
	t.Parallel()
	repo := &stubDashboardRepo{summary: dashdomain.ExecutiveSummary{TotalKm: 250, AvgKmPerRoute: 125}}
	h := newTestHandler(repo)
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/summary?period_start=2026-01-01&period_end=2026-01-31", nil))
	require.Equal(t, http.StatusOK, rr.Code)
}

func TestDashboardHandler_TopRoutesByKm_missingPeriod(t *testing.T) {
	t.Parallel()
	h := newTestHandler(&stubDashboardRepo{})
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/top-routes-by-km", nil))
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestDashboardHandler_TopRoutesByKm_invalidPeriod(t *testing.T) {
	t.Parallel()
	h := newTestHandler(&stubDashboardRepo{})
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/top-routes-by-km?period_start=2026-02-01&period_end=2026-01-01", nil))
	require.Equal(t, http.StatusUnprocessableEntity, rr.Code)
}

func TestDashboardHandler_TopRoutesByKm_ok(t *testing.T) {
	t.Parallel()
	repo := &stubDashboardRepo{topRoutes: []dashdomain.RouteRanking{{RouteID: uuid.New(), RouteName: "R1", TotalKm: 50, Rank: 1}}}
	h := newTestHandler(repo)
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/top-routes-by-km?period_start=2026-01-01&period_end=2026-01-31", nil))
	require.Equal(t, http.StatusOK, rr.Code)
}

func TestDashboardHandler_RouteKmDeviation_missingPeriod(t *testing.T) {
	t.Parallel()
	h := newTestHandler(&stubDashboardRepo{})
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/route-km-deviation", nil))
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestDashboardHandler_RouteKmDeviation_ok(t *testing.T) {
	t.Parallel()
	repo := &stubDashboardRepo{fuel: dashdomain.FuelEfficiencySnapshot{TotalUsefulKm: 100.5}}
	h := newTestHandler(repo)
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/route-km-deviation?period_start=2026-01-01&period_end=2026-01-31", nil))
	require.Equal(t, http.StatusOK, rr.Code)
}

func TestDashboardHandler_Summary_repoError(t *testing.T) {
	t.Parallel()
	h := newTestHandler(&stubDashboardRepo{summaryErr: errors.New("db down")})
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/summary?period_start=2026-01-01&period_end=2026-01-31", nil))
	require.Equal(t, http.StatusInternalServerError, rr.Code)
}

func TestDashboardHandler_Summary_invalidPeriod(t *testing.T) {
	t.Parallel()
	h := newTestHandler(&stubDashboardRepo{})
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/summary?period_start=2026-01-31&period_end=2026-01-01", nil))
	require.Equal(t, http.StatusUnprocessableEntity, rr.Code)
}

func TestDashboardHandler_TopRoutesByKm_repoError(t *testing.T) {
	t.Parallel()
	h := newTestHandler(&stubDashboardRepo{topErr: errors.New("db down")})
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/top-routes-by-km?period_start=2026-01-01&period_end=2026-01-31", nil))
	require.Equal(t, http.StatusInternalServerError, rr.Code)
}

func TestDashboardHandler_RouteKmDeviation_repoError(t *testing.T) {
	t.Parallel()
	h := newTestHandler(&stubDashboardRepo{fuelErr: errors.New("db down")})
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/route-km-deviation?period_start=2026-01-01&period_end=2026-01-31", nil))
	require.Equal(t, http.StatusInternalServerError, rr.Code)
}

func TestDashboardHandler_PotentialSavingsSources_ok(t *testing.T) {
	t.Parallel()
	delta := 12.5
	repo := &stubDashboardRepo{savingsPage: dashdomain.SavingsSourcesPage{
		Items: []dashdomain.SavingsSource{{
			StudyID:        uuid.New(),
			Title:          "Estudo A",
			CreatedAt:      time.Now().UTC(),
			DeltaKm:        &delta,
			AssumptionsRef: "route_optimization_study:x",
		}},
		Pagination: dashdomain.PaginationResult{Page: 1, PerPage: 25, Total: 1, TotalPages: 1},
	}}
	h := newTestHandler(repo)
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/potential-savings-sources?period_start=2026-01-01&period_end=2026-01-31", nil))
	require.Equal(t, http.StatusOK, rr.Code)
}

func TestDashboardHandler_PotentialSavingsSources_missingPeriod(t *testing.T) {
	t.Parallel()
	h := newTestHandler(&stubDashboardRepo{})
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/potential-savings-sources", nil))
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestDashboardHandler_PotentialSavingsSources_repoError(t *testing.T) {
	t.Parallel()
	h := newTestHandler(&stubDashboardRepo{savingsErr: errors.New("db down")})
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/potential-savings-sources?period_start=2026-01-01&period_end=2026-01-31", nil))
	require.Equal(t, http.StatusInternalServerError, rr.Code)
}

func TestDashboardHandler_RouteKmDeviation_withDeviationRoutes(t *testing.T) {
	t.Parallel()
	repo := &stubDashboardRepo{fuel: dashdomain.FuelEfficiencySnapshot{
		TotalUsefulKm: 200,
		TopDeviationRoutes: []dashdomain.FuelEfficiencyRouteDeviation{{
			RouteID:            uuid.New(),
			RouteName:          "R1",
			ConsumptionKmPerLiter: 110,
			RealVsPlannedKmPct: 110,
			DeviationFrom100Pct: 10,
			Rank:               1,
		}},
	}}
	h := newTestHandler(repo)
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/route-km-deviation?period_start=2026-01-01&period_end=2026-01-31&limit=3", nil))
	require.Equal(t, http.StatusOK, rr.Code)
}

func TestDashboardHandler_Summary_withOccupancy(t *testing.T) {
	t.Parallel()
	occ := 72.5
	repo := &stubDashboardRepo{summary: dashdomain.ExecutiveSummary{
		TotalKm:              300,
		AvgKmPerRoute:        150,
		FleetAvgOccupancyPct: &occ,
	}}
	h := newTestHandler(repo)
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/summary?period_start=2026-01-01&period_end=2026-01-31&include_low_reliability=1", nil))
	require.Equal(t, http.StatusOK, rr.Code)
}
