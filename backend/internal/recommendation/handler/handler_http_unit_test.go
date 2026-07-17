package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	recapp "github.com/FlavioVilaca/tracking/internal/recommendation/application"
	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
	rechandler "github.com/FlavioVilaca/tracking/internal/recommendation/handler"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

type allowPerm struct{}

func (allowPerm) GetPermissions(context.Context, string) ([]string, error) {
	return []string{"recommendation.read"}, nil
}

func (allowPerm) HasPermission(context.Context, string, string) (bool, error) {
	return true, nil
}

type stubRepo struct {
	insights []domain.Insight
}

func (s *stubRepo) ListActive(context.Context, uuid.UUID, domain.InsightFilter) ([]domain.Insight, int64, error) {
	return s.insights, int64(len(s.insights)), nil
}
func (s *stubRepo) GetByID(context.Context, uuid.UUID, uuid.UUID) (domain.Insight, error) {
	if len(s.insights) > 0 {
		return s.insights[0], nil
	}
	return domain.Insight{}, domain.ErrInsightNotFound
}
func (s *stubRepo) InsertBatch(context.Context, []domain.Insight) error { return nil }
func (s *stubRepo) Dismiss(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, string) (domain.Insight, error) {
	now := time.Now().UTC()
	ins := s.insights[0]
	ins.DismissedAt = &now
	return ins, nil
}
func (s *stubRepo) Snooze(context.Context, uuid.UUID, uuid.UUID, time.Time, uuid.UUID) (domain.Insight, error) {
	return s.insights[0], nil
}
func (s *stubRepo) UpsertTypeRouteSnooze(context.Context, domain.TypeRouteSnooze) error { return nil }
func (s *stubRepo) ActiveTypeRouteSnoozes(context.Context, uuid.UUID) ([]domain.TypeRouteSnooze, error) {
	return nil, nil
}
func (s *stubRepo) CarryForwardState(context.Context, uuid.UUID, []domain.Insight) error { return nil }

type fixedClock struct{ t time.Time }

func (f fixedClock) Now() time.Time { return f.t }

type denyPerm struct{}

func (denyPerm) GetPermissions(context.Context, string) ([]string, error) {
	return nil, nil
}

func (denyPerm) HasPermission(context.Context, string, string) (bool, error) {
	return false, nil
}

type errPerm struct{}

func (errPerm) GetPermissions(context.Context, string) ([]string, error) {
	return nil, errors.New("perm cache down")
}

func (errPerm) HasPermission(context.Context, string, string) (bool, error) {
	return false, errors.New("perm cache down")
}

type fullStubRepo struct {
	stubRepo
	snoozeErr bool
}

func (s *fullStubRepo) Snooze(ctx context.Context, tenantID, id uuid.UUID, until time.Time, userID uuid.UUID) (domain.Insight, error) {
	if s.snoozeErr {
		return domain.Insight{}, domain.ErrSnoozeInPast
	}
	return s.stubRepo.Snooze(ctx, tenantID, id, until, userID)
}

func newTestHandler(t *testing.T, repo domain.InsightRepository, perm middleware.PermissionCache, withGen bool) *rechandler.Handler {
	t.Helper()
	now := time.Now().UTC()
	var genUC *recapp.GenerateInsightsUseCase
	if withGen {
		genUC = recapp.NewGenerateInsightsUseCase(
			nil,
			nil,
			nil,
			repo,
			nil,
			domain.DefaultThresholds(),
			fixedClock{t: now},
		)
	}
	return rechandler.New(
		recapp.NewListInsightsUseCase(repo),
		recapp.NewGetInsightUseCase(repo),
		recapp.NewDismissInsightUseCase(repo),
		recapp.NewSnoozeInsightUseCase(repo, fixedClock{t: now}),
		recapp.NewUpsertTypeRouteSnoozeUseCase(repo, fixedClock{t: now}),
		genUC,
		perm,
	)
}

func mountTestRouter(t *testing.T, h *rechandler.Handler, tenantID uuid.UUID, role string) *httptest.Server {
	t.Helper()
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c := middleware.WithTenantID(r.Context(), tenantID)
			c = middleware.WithUserID(c, uuid.New())
			c = middleware.WithUserRole(c, role)
			next.ServeHTTP(w, r.WithContext(c))
		})
	})
	r.Mount("/api/v1/recommendations", h.Routes())
	r.Mount("/api/v1/internal/recommendations", h.InternalRoutes())
	return httptest.NewServer(r)
}

func TestHandler_listInsights_badFilters(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	h := newTestHandler(t, &stubRepo{}, allowPerm{}, false)
	srv := mountTestRouter(t, h, tenantID, "route_manager")
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/recommendations?insight_type=invalid")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	resp2, err := http.Get(srv.URL + "/api/v1/recommendations?severity=invalid")
	require.NoError(t, err)
	defer resp2.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp2.StatusCode)
}

func TestHandler_getInsight_ok(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	insID := uuid.New()
	impact := 12.5
	repo := &stubRepo{insights: []domain.Insight{{
		ID: insID, TenantID: tenantID, InsightType: domain.InsightGeoOverlap,
		Severity: domain.SeverityWarning, Title: "T", Summary: "S",
		Context: json.RawMessage(`{"metrics":{"overlap_points":3}}`),
		RelatedRouteIDs: []uuid.UUID{uuid.New(), uuid.New()},
		EstimatedImpactScore: &impact,
		ValidFrom: time.Now(), ValidUntil: time.Now().Add(time.Hour), CreatedAt: time.Now(),
	}}}
	h := newTestHandler(t, repo, allowPerm{}, false)
	srv := mountTestRouter(t, h, tenantID, "finance")
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/recommendations/" + insID.String())
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestHandler_getInsight_badID(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t, &stubRepo{}, allowPerm{}, false)
	srv := mountTestRouter(t, h, uuid.New(), "finance")
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/recommendations/not-a-uuid")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestHandler_dismissInsight_withNote(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	insID := uuid.New()
	repo := &stubRepo{insights: []domain.Insight{{
		ID: insID, TenantID: tenantID, InsightType: domain.InsightLowOccupancy,
		Severity: domain.SeverityInfo, Title: "T", Summary: "S",
		Context: json.RawMessage(`{}`), ValidFrom: time.Now(), ValidUntil: time.Now().Add(time.Hour),
		CreatedAt: time.Now(),
	}}}
	h := newTestHandler(t, repo, allowPerm{}, false)
	srv := mountTestRouter(t, h, tenantID, "tenant_admin")
	defer srv.Close()

	body := `{"data":{"type":"recommendation_dismiss","attributes":{"note":"falso positivo"}}}`
	resp, err := http.Post(
		srv.URL+"/api/v1/recommendations/"+insID.String()+"/dismiss",
		"application/json",
		strings.NewReader(body),
	)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestHandler_snoozeInsight_ok(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	insID := uuid.New()
	repo := &stubRepo{insights: []domain.Insight{{
		ID: insID, TenantID: tenantID, InsightType: domain.InsightLowKmPerLiter,
		Severity: domain.SeverityCritical, Title: "T", Summary: "S",
		Context: json.RawMessage(`{}`), ValidFrom: time.Now(), ValidUntil: time.Now().Add(time.Hour),
		CreatedAt: time.Now(),
	}}}
	h := newTestHandler(t, repo, allowPerm{}, false)
	srv := mountTestRouter(t, h, tenantID, "route_manager")
	defer srv.Close()

	until := time.Now().UTC().Add(72 * time.Hour).Format(time.RFC3339)
	payload := map[string]any{
		"data": map[string]any{
			"type": "recommendation_snooze",
			"attributes": map[string]any{"snooze_until": until},
		},
	}
	raw, _ := json.Marshal(payload)
	resp, err := http.Post(
		srv.URL+"/api/v1/recommendations/"+insID.String()+"/snooze",
		"application/json",
		bytes.NewReader(raw),
	)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestHandler_snoozeInsight_validation(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	insID := uuid.New()
	repo := &stubRepo{insights: []domain.Insight{{ID: insID, TenantID: tenantID}}}
	h := newTestHandler(t, repo, allowPerm{}, false)
	srv := mountTestRouter(t, h, tenantID, "route_manager")
	defer srv.Close()

	resp, err := http.Post(
		srv.URL+"/api/v1/recommendations/"+insID.String()+"/snooze",
		"application/json",
		strings.NewReader(`{}`),
	)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	resp2, err := http.Post(
		srv.URL+"/api/v1/recommendations/"+insID.String()+"/snooze",
		"application/json",
		strings.NewReader(`{"data":{"type":"wrong","attributes":{"snooze_until":"2026-12-01T00:00:00Z"}}}`),
	)
	require.NoError(t, err)
	defer resp2.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp2.StatusCode)
}

func TestHandler_upsertTypeRouteSnooze_ok(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t, &stubRepo{}, allowPerm{}, false)
	srv := mountTestRouter(t, h, uuid.New(), "finance")
	defer srv.Close()

	until := time.Now().UTC().Add(48 * time.Hour).Format(time.RFC3339)
	payload := map[string]any{
		"data": map[string]any{
			"type": "recommendation_type_route_snooze",
			"attributes": map[string]any{
				"insight_type": "low_occupancy",
				"route_id":     uuid.New().String(),
				"snooze_until": until,
			},
		},
	}
	raw, _ := json.Marshal(payload)
	resp, err := http.Post(srv.URL+"/api/v1/recommendations/snoozes", "application/json", bytes.NewReader(raw))
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusCreated, resp.StatusCode)
}

func TestHandler_upsertTypeRouteSnooze_badRoute(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t, &stubRepo{}, allowPerm{}, false)
	srv := mountTestRouter(t, h, uuid.New(), "finance")
	defer srv.Close()

	payload := `{"data":{"type":"recommendation_type_route_snooze","attributes":{"insight_type":"low_occupancy","route_id":"bad","snooze_until":"2026-12-01T00:00:00Z"}}}`
	resp, err := http.Post(srv.URL+"/api/v1/recommendations/snoozes", "application/json", strings.NewReader(payload))
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestHandler_runGeneration_ok(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t, &stubRepo{}, allowPerm{}, true)
	srv := mountTestRouter(t, h, uuid.New(), "tenant_admin")
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/api/v1/internal/recommendations/run-generation", "application/json", nil)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestHandler_forbiddenWithoutPermission(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t, &stubRepo{}, denyPerm{}, false)
	srv := mountTestRouter(t, h, uuid.New(), "route_manager")
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/recommendations")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
}

type errRepo struct {
	stubRepo
	listErr error
}

func (e *errRepo) ListActive(context.Context, uuid.UUID, domain.InsightFilter) ([]domain.Insight, int64, error) {
	if e.listErr != nil {
		return nil, 0, e.listErr
	}
	return e.stubRepo.ListActive(context.Background(), uuid.UUID{}, domain.InsightFilter{})
}

func TestHandler_listInsights_repoError(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t, &errRepo{listErr: errors.New("db down")}, allowPerm{}, false)
	srv := mountTestRouter(t, h, uuid.New(), "route_manager")
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/recommendations")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
}

func TestHandler_snoozeInsight_pastDate(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	insID := uuid.New()
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	repo := &stubRepo{insights: []domain.Insight{{ID: insID, TenantID: tenantID}}}
	h := rechandler.New(
		recapp.NewListInsightsUseCase(repo),
		recapp.NewGetInsightUseCase(repo),
		recapp.NewDismissInsightUseCase(repo),
		recapp.NewSnoozeInsightUseCase(repo, fixedClock{t: now}),
		recapp.NewUpsertTypeRouteSnoozeUseCase(repo, fixedClock{t: now}),
		nil,
		allowPerm{},
	)
	srv := mountTestRouter(t, h, tenantID, "route_manager")
	defer srv.Close()

	past := now.Add(-time.Hour).Format(time.RFC3339)
	payload := fmt.Sprintf(`{"data":{"type":"recommendation_snooze","attributes":{"snooze_until":"%s"}}}`, past)
	resp, err := http.Post(
		srv.URL+"/api/v1/recommendations/"+insID.String()+"/snooze",
		"application/json",
		strings.NewReader(payload),
	)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestHandler_dismissInsight_badID(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t, &stubRepo{}, allowPerm{}, false)
	srv := mountTestRouter(t, h, uuid.New(), "route_manager")
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/api/v1/recommendations/not-uuid/dismiss", "application/json", nil)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestHandler_upsertTypeRouteSnooze_wrongType(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t, &stubRepo{}, allowPerm{}, false)
	srv := mountTestRouter(t, h, uuid.New(), "finance")
	defer srv.Close()

	payload := `{"data":{"type":"wrong","attributes":{"insight_type":"low_occupancy","route_id":"` + uuid.New().String() + `","snooze_until":"2026-12-01T00:00:00Z"}}}`
	resp, err := http.Post(srv.URL+"/api/v1/recommendations/snoozes", "application/json", strings.NewReader(payload))
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestHandler_listInsights_includeDismissed(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	repo := &stubRepo{insights: []domain.Insight{{ID: uuid.New(), TenantID: tenantID}}}
	h := newTestHandler(t, repo, allowPerm{}, false)
	srv := mountTestRouter(t, h, tenantID, "route_manager")
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/recommendations?include_dismissed=true&insight_type=low_occupancy&severity=info")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}
