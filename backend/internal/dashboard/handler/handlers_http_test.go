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
	summary dashdomain.ExecutiveSummary
}

func (s *stubDashboardRepo) GetExecutiveSummary(_ context.Context, _ uuid.UUID, _, _ time.Time, includeLowReliability bool) (dashdomain.ExecutiveSummary, error) {
	out := s.summary
	out.IncludeLowReliability = includeLowReliability
	return out, nil
}
func (s *stubDashboardRepo) GetTopRoutesByCost(context.Context, uuid.UUID, time.Time, time.Time, int, bool) ([]dashdomain.RouteRanking, error) {
	return nil, nil
}
func (s *stubDashboardRepo) GetRecommendationCounts(context.Context, uuid.UUID) (dashdomain.RecommendationCounts, error) {
	return dashdomain.RecommendationCounts{OpenBySeverity: map[string]int{}}, nil
}
func (s *stubDashboardRepo) GetPotentialSavingsSources(context.Context, uuid.UUID, time.Time, time.Time, int, int) (dashdomain.SavingsSourcesPage, error) {
	return dashdomain.SavingsSourcesPage{}, nil
}
func (s *stubDashboardRepo) GetCnhAlerts(context.Context, uuid.UUID, int) (dashdomain.CnhAlertsSnapshot, error) {
	return dashdomain.CnhAlertsSnapshot{}, nil
}
func (s *stubDashboardRepo) GetFuelEfficiency(context.Context, uuid.UUID, time.Time, time.Time, int, bool) (dashdomain.FuelEfficiencySnapshot, error) {
	return dashdomain.FuelEfficiencySnapshot{}, nil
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

func TestDashboardHandler_Unconfigured(t *testing.T) {
	t.Parallel()
	h := dashhandler.New(nil, nil, nil, nil, nil, nil)
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/summary?period_start=2026-01-01&period_end=2026-01-31", nil))
	require.Equal(t, http.StatusInternalServerError, rr.Code)
}

func TestDashboardHandler_Summary_missingPeriod(t *testing.T) {
	t.Parallel()
	repo := &stubDashboardRepo{}
	h := dashhandler.New(
		dashapp.NewGetSummaryUseCase(repo),
		dashapp.NewGetTopRoutesUseCase(repo),
		dashapp.NewGetRecommendationsSnapshotUseCase(repo),
		dashapp.NewListPotentialSavingsSourcesUseCase(repo),
		nil,
		nil,
	)
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/summary", nil))
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestDashboardHandler_Summary_ok(t *testing.T) {
	t.Parallel()
	snapID := uuid.New()
	occ := 72.5
	repo := &stubDashboardRepo{summary: dashdomain.ExecutiveSummary{
		PeriodStart:             time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		PeriodEnd:               time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
		ConsolidationSnapshotID: &snapID,
		TotalCost:               1000,
		AvgCostPerKm:            2.5,
		FleetAvgOccupancyPct:    &occ,
		Currency:                dashdomain.CurrencyBRL,
	}}
	h := dashhandler.New(
		dashapp.NewGetSummaryUseCase(repo),
		dashapp.NewGetTopRoutesUseCase(repo),
		dashapp.NewGetRecommendationsSnapshotUseCase(repo),
		dashapp.NewListPotentialSavingsSourcesUseCase(repo),
		nil,
		nil,
	)
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/summary?period_start=2026-01-01&period_end=2026-01-31", nil))
	require.Equal(t, http.StatusOK, rr.Code)

	var env struct {
		Data struct {
			Type       string         `json:"type"`
			Attributes map[string]any `json:"attributes"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &env))
	require.Equal(t, "executive_dashboard_summary", env.Data.Type)
	require.InDelta(t, 1000.0, env.Data.Attributes["total_cost"].(float64), 0.01)
	require.Equal(t, snapID.String(), env.Data.Attributes["consolidation_snapshot_id"])
}

func TestDashboardHandler_RecommendationsSnapshot_ok(t *testing.T) {
	t.Parallel()
	repo := &stubDashboardRepo{}
	h := dashhandler.New(
		dashapp.NewGetSummaryUseCase(repo),
		dashapp.NewGetTopRoutesUseCase(repo),
		dashapp.NewGetRecommendationsSnapshotUseCase(&stubDashboardRepo{}),
		dashapp.NewListPotentialSavingsSourcesUseCase(repo),
		nil,
		nil,
	)
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/recommendations-snapshot", nil))
	require.Equal(t, http.StatusOK, rr.Code)
}

func TestDashboardHandler_TopRoutes_ok(t *testing.T) {
	t.Parallel()
	repo := &stubDashboardRepo{}
	h := dashhandler.New(
		dashapp.NewGetSummaryUseCase(repo),
		dashapp.NewGetTopRoutesUseCase(&topRoutesStubRepo{}),
		dashapp.NewGetRecommendationsSnapshotUseCase(repo),
		dashapp.NewListPotentialSavingsSourcesUseCase(repo),
		nil,
		nil,
	)
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/top-routes-by-cost?period_start=2026-01-01&period_end=2026-01-31&limit=3", nil))
	require.Equal(t, http.StatusOK, rr.Code)
	var env struct {
		Data []map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &env))
	require.Len(t, env.Data, 1)
}

func TestDashboardHandler_SavingsSources_ok(t *testing.T) {
	t.Parallel()
	repo := &stubDashboardRepo{}
	h := dashhandler.New(
		dashapp.NewGetSummaryUseCase(repo),
		dashapp.NewGetTopRoutesUseCase(repo),
		dashapp.NewGetRecommendationsSnapshotUseCase(repo),
		dashapp.NewListPotentialSavingsSourcesUseCase(&savingsStubRepo{}),
		nil,
		nil,
	)
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/potential-savings-sources?period_start=2026-01-01&period_end=2026-01-31", nil))
	require.Equal(t, http.StatusOK, rr.Code)
	var env struct {
		Data       []map[string]any `json:"data"`
		Pagination map[string]any   `json:"pagination"`
	}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &env))
	require.NotEmpty(t, env.Data[0]["attributes"].(map[string]any)["assumptions_ref"])
}

func TestDashboardHandler_Summary_invalidPeriodFormat(t *testing.T) {
	t.Parallel()
	repo := &stubDashboardRepo{}
	h := dashhandler.New(
		dashapp.NewGetSummaryUseCase(repo),
		dashapp.NewGetTopRoutesUseCase(repo),
		dashapp.NewGetRecommendationsSnapshotUseCase(repo),
		dashapp.NewListPotentialSavingsSourcesUseCase(repo),
		nil,
		nil,
	)
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/summary?period_start=bad&period_end=2026-01-31", nil))
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestDashboardHandler_Endpoints_unconfigured(t *testing.T) {
	t.Parallel()
	r := newTestRouter(dashhandler.New(nil, nil, nil, nil, nil, nil))
	cases := []struct {
		path string
	}{
		{"/dashboard/top-routes-by-cost?period_start=2026-01-01&period_end=2026-01-31"},
		{"/dashboard/recommendations-snapshot"},
		{"/dashboard/potential-savings-sources?period_start=2026-01-01&period_end=2026-01-31"},
	}
	for _, tc := range cases {
		rr := httptest.NewRecorder()
		r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, tc.path, nil))
		require.Equal(t, http.StatusInternalServerError, rr.Code, tc.path)
	}
}

func TestDashboardHandler_TopRoutes_missingPeriod(t *testing.T) {
	t.Parallel()
	repo := &stubDashboardRepo{}
	h := dashhandler.New(
		dashapp.NewGetSummaryUseCase(repo),
		dashapp.NewGetTopRoutesUseCase(repo),
		dashapp.NewGetRecommendationsSnapshotUseCase(repo),
		dashapp.NewListPotentialSavingsSourcesUseCase(repo),
		nil,
		nil,
	)
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/top-routes-by-cost", nil))
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

type topRoutesStubRepo struct{ stubDashboardRepo }

func (topRoutesStubRepo) GetTopRoutesByCost(context.Context, uuid.UUID, time.Time, time.Time, int, bool) ([]dashdomain.RouteRanking, error) {
	return []dashdomain.RouteRanking{{RouteID: uuid.New(), RouteName: "R1", TotalCost: 10, Rank: 1}}, nil
}

type savingsStubRepo struct{ stubDashboardRepo }

func (savingsStubRepo) GetPotentialSavingsSources(context.Context, uuid.UUID, time.Time, time.Time, int, int) (dashdomain.SavingsSourcesPage, error) {
	return dashdomain.SavingsSourcesPage{
		Items: []dashdomain.SavingsSource{{
			SimulationID:           uuid.New(),
			Title:                  "Sim",
			EstimatedSavingsAmount: 100,
			CurrencyCode:           dashdomain.CurrencyBRL,
			AssumptionsRef:         "simulation:x;algorithm:v1",
		}},
		Pagination: dashdomain.PaginationResult{Page: 1, PerPage: 25, Total: 1, TotalPages: 1},
	}, nil
}

func TestDashboardHandler_Summary_minimalAttributes(t *testing.T) {
	t.Parallel()
	repo := &stubDashboardRepo{summary: dashdomain.ExecutiveSummary{
		PeriodStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		PeriodEnd:   time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
		TotalCost:   500,
		Currency:    dashdomain.CurrencyBRL,
	}}
	h := dashhandler.New(
		dashapp.NewGetSummaryUseCase(repo),
		dashapp.NewGetTopRoutesUseCase(repo),
		dashapp.NewGetRecommendationsSnapshotUseCase(repo),
		dashapp.NewListPotentialSavingsSourcesUseCase(repo),
		nil,
		nil,
	)
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/summary?period_start=2026-01-01&period_end=2026-01-31&include_low_reliability=1", nil))
	require.Equal(t, http.StatusOK, rr.Code)

	var env struct {
		Data struct {
			Attributes map[string]any `json:"attributes"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &env))
	require.InDelta(t, 500.0, env.Data.Attributes["total_cost"].(float64), 0.01)
	require.Equal(t, true, env.Data.Attributes["include_low_reliability"])
	_, hasSnap := env.Data.Attributes["consolidation_snapshot_id"]
	require.False(t, hasSnap)
	_, hasOcc := env.Data.Attributes["fleet_avg_occupancy_pct"]
	require.False(t, hasOcc)
}

func TestDashboardHandler_TopRoutes_parseLimit(t *testing.T) {
	t.Parallel()
	repo := &stubDashboardRepo{}
	h := dashhandler.New(
		dashapp.NewGetSummaryUseCase(repo),
		dashapp.NewGetTopRoutesUseCase(&limitCaptureRepo{}),
		dashapp.NewGetRecommendationsSnapshotUseCase(repo),
		dashapp.NewListPotentialSavingsSourcesUseCase(repo),
		nil,
		nil,
	)
	r := newTestRouter(h)

	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/top-routes-by-cost?period_start=2026-01-01&period_end=2026-01-31&limit=abc", nil))
	require.Equal(t, http.StatusOK, rr.Code)

	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/top-routes-by-cost?period_start=2026-01-01&period_end=2026-01-31&limit=99", nil))
	require.Equal(t, http.StatusOK, rr.Code)
}

func TestDashboardHandler_SavingsSources_missingPeriod(t *testing.T) {
	t.Parallel()
	repo := &stubDashboardRepo{}
	h := dashhandler.New(
		dashapp.NewGetSummaryUseCase(repo),
		dashapp.NewGetTopRoutesUseCase(repo),
		dashapp.NewGetRecommendationsSnapshotUseCase(repo),
		dashapp.NewListPotentialSavingsSourcesUseCase(repo),
		nil,
		nil,
	)
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/potential-savings-sources", nil))
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestDashboardHandler_RecommendationsSnapshot_nilSeverityMap(t *testing.T) {
	t.Parallel()
	repo := &stubDashboardRepo{}
	h := dashhandler.New(
		dashapp.NewGetSummaryUseCase(repo),
		dashapp.NewGetTopRoutesUseCase(repo),
		dashapp.NewGetRecommendationsSnapshotUseCase(&nilSeverityRepo{}),
		dashapp.NewListPotentialSavingsSourcesUseCase(repo),
		nil,
		nil,
	)
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/recommendations-snapshot", nil))
	require.Equal(t, http.StatusOK, rr.Code)

	var env struct {
		Data struct {
			Attributes struct {
				OpenBySeverity map[string]int `json:"open_by_severity"`
			} `json:"attributes"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &env))
	require.NotNil(t, env.Data.Attributes.OpenBySeverity)
}

func TestDashboardHandler_Summary_repoError(t *testing.T) {
	t.Parallel()
	repo := &errorStubRepo{err: errors.New("db down")}
	h := dashhandler.New(
		dashapp.NewGetSummaryUseCase(repo),
		dashapp.NewGetTopRoutesUseCase(repo),
		dashapp.NewGetRecommendationsSnapshotUseCase(repo),
		dashapp.NewListPotentialSavingsSourcesUseCase(repo),
		nil,
		nil,
	)
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/summary?period_start=2026-01-01&period_end=2026-01-31", nil))
	require.Equal(t, http.StatusInternalServerError, rr.Code)
}

type limitCaptureRepo struct{ stubDashboardRepo }

func (limitCaptureRepo) GetTopRoutesByCost(context.Context, uuid.UUID, time.Time, time.Time, int, bool) ([]dashdomain.RouteRanking, error) {
	return nil, nil
}

type nilSeverityRepo struct{ stubDashboardRepo }

func (nilSeverityRepo) GetRecommendationCounts(context.Context, uuid.UUID) (dashdomain.RecommendationCounts, error) {
	return dashdomain.RecommendationCounts{}, nil
}

type errorStubRepo struct {
	stubDashboardRepo
	err error
}

func (e *errorStubRepo) GetExecutiveSummary(context.Context, uuid.UUID, time.Time, time.Time, bool) (dashdomain.ExecutiveSummary, error) {
	return dashdomain.ExecutiveSummary{}, e.err
}
