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
	recommendations dashdomain.RecommendationCounts
	fuel            dashdomain.FuelEfficiencySnapshot
	recErr          error
	fuelErr         error
}

func (s *stubDashboardRepo) GetExecutiveSummary(context.Context, uuid.UUID, time.Time, time.Time, bool) (dashdomain.ExecutiveSummary, error) {
	return dashdomain.ExecutiveSummary{}, nil
}
func (s *stubDashboardRepo) GetTopRoutesByCost(context.Context, uuid.UUID, time.Time, time.Time, int, bool) ([]dashdomain.RouteRanking, error) {
	return nil, nil
}
func (s *stubDashboardRepo) GetRecommendationCounts(_ context.Context, _ uuid.UUID) (dashdomain.RecommendationCounts, error) {
	if s.recErr != nil {
		return dashdomain.RecommendationCounts{}, s.recErr
	}
	return s.recommendations, nil
}
func (s *stubDashboardRepo) GetPotentialSavingsSources(context.Context, uuid.UUID, time.Time, time.Time, int, int) (dashdomain.SavingsSourcesPage, error) {
	return dashdomain.SavingsSourcesPage{}, nil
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

func TestDashboardHandler_Unconfigured(t *testing.T) {
	t.Parallel()
	h := dashhandler.New(nil, nil)
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/recommendations-snapshot", nil))
	require.Equal(t, http.StatusInternalServerError, rr.Code)
}

func TestDashboardHandler_RecommendationsSnapshot_ok(t *testing.T) {
	t.Parallel()
	repo := &stubDashboardRepo{recommendations: dashdomain.RecommendationCounts{OpenBySeverity: map[string]int{"high": 2}}}
	h := dashhandler.New(dashapp.NewGetRecommendationsSnapshotUseCase(repo), nil)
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
	h := dashhandler.New(dashapp.NewGetRecommendationsSnapshotUseCase(repo), nil)
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/recommendations-snapshot", nil))
	require.Equal(t, http.StatusInternalServerError, rr.Code)
}

func TestDashboardHandler_FuelEfficiency_missingPeriod(t *testing.T) {
	t.Parallel()
	repo := &stubDashboardRepo{}
	h := dashhandler.New(nil, dashapp.NewGetFuelEfficiencyUseCase(repo))
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/fuel-efficiency", nil))
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestDashboardHandler_FuelEfficiency_ok(t *testing.T) {
	t.Parallel()
	repo := &stubDashboardRepo{fuel: dashdomain.FuelEfficiencySnapshot{FleetAvgKmPerLiter: 10.5}}
	h := dashhandler.New(nil, dashapp.NewGetFuelEfficiencyUseCase(repo))
	r := newTestRouter(h)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dashboard/fuel-efficiency?period_start=2026-01-01&period_end=2026-01-31", nil))
	require.Equal(t, http.StatusOK, rr.Code)
}
