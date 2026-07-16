package application_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/recommendation/application"
	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
)

type fakeClock struct{ t time.Time }

func (f fakeClock) Now() time.Time { return f.t }

type fakeRepo struct {
	insights []domain.Insight
	total    int64
	dismiss  bool
	snooze   bool
	carry    bool
	insert   bool
	typeSnz  bool
	get      *domain.Insight
}

func (f *fakeRepo) ListActive(context.Context, uuid.UUID, domain.InsightFilter) ([]domain.Insight, int64, error) {
	return f.insights, f.total, nil
}

func (f *fakeRepo) GetByID(context.Context, uuid.UUID, uuid.UUID) (domain.Insight, error) {
	if f.get != nil {
		return *f.get, nil
	}
	return domain.Insight{}, domain.ErrInsightNotFound
}

func (f *fakeRepo) InsertBatch(_ context.Context, insights []domain.Insight) error {
	f.insert = true
	f.insights = append(f.insights, insights...)
	return nil
}

func (f *fakeRepo) Dismiss(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, string) (domain.Insight, error) {
	f.dismiss = true
	now := time.Now().UTC()
	ins := domain.Insight{ID: uuid.New(), DismissedAt: &now}
	return ins, nil
}

func (f *fakeRepo) Snooze(context.Context, uuid.UUID, uuid.UUID, time.Time, uuid.UUID) (domain.Insight, error) {
	f.snooze = true
	until := time.Now().UTC().Add(24 * time.Hour)
	ins := domain.Insight{ID: uuid.New(), SnoozeUntil: &until}
	return ins, nil
}

func (f *fakeRepo) UpsertTypeRouteSnooze(context.Context, domain.TypeRouteSnooze) error {
	f.typeSnz = true
	return nil
}

func (f *fakeRepo) ActiveTypeRouteSnoozes(context.Context, uuid.UUID) ([]domain.TypeRouteSnooze, error) {
	return nil, nil
}

func (f *fakeRepo) CarryForwardState(context.Context, uuid.UUID, []domain.Insight) error {
	f.carry = true
	return nil
}

type fakeOccupancy struct{ occ []domain.RouteOccupancy }

func (f fakeOccupancy) GetActiveRouteOccupancy(context.Context, uuid.UUID) ([]domain.RouteOccupancy, error) {
	return f.occ, nil
}

type fakeConsolidation struct{ metrics []domain.RouteMetrics }

func (f fakeConsolidation) GetLatestReliableRouteMetrics(context.Context, uuid.UUID) ([]domain.RouteMetrics, error) {
	return f.metrics, nil
}

type fakeRoutes struct{ routes []domain.RouteWithPickups }

func (f fakeRoutes) GetActiveRoutesWithPickups(context.Context, uuid.UUID) ([]domain.RouteWithPickups, error) {
	return f.routes, nil
}

type fakeTenants struct{ ids []uuid.UUID }

func (f fakeTenants) ActiveTenantIDs(context.Context) ([]uuid.UUID, error) {
	return f.ids, nil
}

func TestListInsightsUseCase(t *testing.T) {
	t.Parallel()
	repo := &fakeRepo{insights: []domain.Insight{{ID: uuid.New()}}, total: 1}
	uc := application.NewListInsightsUseCase(repo)
	out, err := uc.Execute(context.Background(), application.ListInsightsInput{
		TenantID: uuid.New(),
		Filter:   domain.InsightFilter{Page: 1, PerPage: 10},
	})
	require.NoError(t, err)
	assert.Len(t, out.Items, 1)
}

func TestGetInsightUseCase_notFound(t *testing.T) {
	t.Parallel()
	uc := application.NewGetInsightUseCase(&fakeRepo{})
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New())
	assert.ErrorIs(t, err, domain.ErrInsightNotFound)
}

func TestDismissInsightUseCase(t *testing.T) {
	t.Parallel()
	repo := &fakeRepo{}
	uc := application.NewDismissInsightUseCase(repo)
	_, err := uc.Execute(context.Background(), application.DismissInsightInput{
		TenantID: uuid.New(), InsightID: uuid.New(), UserID: uuid.New(), Note: "ok",
	})
	require.NoError(t, err)
	assert.True(t, repo.dismiss)
}

func TestSnoozeInsightUseCase_pastDate(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 30, 12, 0, 0, 0, time.UTC)
	uc := application.NewSnoozeInsightUseCase(&fakeRepo{}, fakeClock{t: now})
	_, err := uc.Execute(context.Background(), application.SnoozeInsightInput{
		TenantID: uuid.New(), InsightID: uuid.New(), UserID: uuid.New(),
		SnoozeUntil: now.Add(-time.Hour),
	})
	assert.ErrorIs(t, err, domain.ErrSnoozeInPast)
}

func TestSnoozeInsightUseCase_ok(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 30, 12, 0, 0, 0, time.UTC)
	repo := &fakeRepo{}
	uc := application.NewSnoozeInsightUseCase(repo, fakeClock{t: now})
	_, err := uc.Execute(context.Background(), application.SnoozeInsightInput{
		TenantID: uuid.New(), InsightID: uuid.New(), UserID: uuid.New(),
		SnoozeUntil: now.Add(48 * time.Hour),
	})
	require.NoError(t, err)
	assert.True(t, repo.snooze)
}

func TestUpsertTypeRouteSnoozeUseCase(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 30, 12, 0, 0, 0, time.UTC)
	repo := &fakeRepo{}
	uc := application.NewUpsertTypeRouteSnoozeUseCase(repo, fakeClock{t: now})
	err := uc.Execute(context.Background(), application.UpsertTypeRouteSnoozeInput{
		TenantID: uuid.New(), InsightType: domain.InsightLowOccupancy,
		RouteID: uuid.New(), SnoozeUntil: now.Add(24 * time.Hour), UserID: uuid.New(),
	})
	require.NoError(t, err)
	assert.True(t, repo.typeSnz)
}

func TestGenerateInsightsUseCase_carryForwardAndInsert(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	repo := &fakeRepo{}
	now := time.Date(2026, 5, 30, 6, 0, 0, 0, time.UTC)
	uc := application.NewGenerateInsightsUseCase(
		nil,
		fakeOccupancy{occ: []domain.RouteOccupancy{{
			RouteID: uuid.New(), ClientID: uuid.New(), RouteCode: "LO",
			ActivePassengers: 2, VehicleCapacity: 20,
		}}},
		nil, repo, fakeTenants{ids: []uuid.UUID{tenantID}},
		domain.DefaultThresholds(), fakeClock{t: now},
	)
	n, err := uc.Run(context.Background(), tenantID, now)
	require.NoError(t, err)
	assert.Greater(t, n, 0)
	assert.True(t, repo.carry)
	assert.True(t, repo.insert)
}

func TestGenerateInsightsUseCase_isolatesTenantErrors(t *testing.T) {
	t.Parallel()
	t1, t2 := uuid.New(), uuid.New()
	repo := &fakeRepo{}
	now := time.Now().UTC()
	uc := application.NewGenerateInsightsUseCase(
		nil,
		fakeOccupancy{occ: []domain.RouteOccupancy{{
			RouteID: uuid.New(), ClientID: uuid.New(), RouteCode: "X",
			ActivePassengers: 1, VehicleCapacity: 10,
		}}},
		nil, repo, fakeTenants{ids: []uuid.UUID{t1, t2}},
		domain.DefaultThresholds(), fakeClock{t: now},
	)
	total, err := uc.RunForAllTenants(context.Background(), now)
	require.NoError(t, err)
	assert.Greater(t, total, 0)
}

func TestGenerationTicker_RunOnce(t *testing.T) {
	t.Parallel()
	repo := &fakeRepo{}
	uc := application.NewGenerateInsightsUseCase(
		nil,
		fakeOccupancy{occ: []domain.RouteOccupancy{{
			RouteID: uuid.New(), ClientID: uuid.New(), RouteCode: "T",
			ActivePassengers: 1, VehicleCapacity: 10,
		}}},
		nil, repo, fakeTenants{ids: []uuid.UUID{uuid.New()}},
		domain.DefaultThresholds(), fakeClock{t: time.Now().UTC()},
	)
	ticker := application.NewGenerationTicker(uc, time.Hour)
	n, err := ticker.RunOnce(context.Background())
	require.NoError(t, err)
	assert.Greater(t, n, 0)
}

func TestInsightContextFromGeneration(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	now := time.Now().UTC()
	insights := domain.DetectLowOccupancy(tenantID, []domain.RouteOccupancy{{
		RouteID: uuid.New(), ClientID: uuid.New(), RouteCode: "CTX",
		ActivePassengers: 2, VehicleCapacity: 20,
	}}, domain.DefaultThresholds(), now, now.Add(time.Hour), "j")
	require.NotEmpty(t, insights)
	var ctx domain.InsightContext
	require.NoError(t, json.Unmarshal(insights[0].Context, &ctx))
	assert.NotEmpty(t, ctx.Metrics)
	assert.NotNil(t, ctx.SimulationPrefill)
}
