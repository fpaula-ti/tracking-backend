package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/recommendation/application"
	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
)

type errOccupancy struct{}

func (errOccupancy) GetActiveRouteOccupancy(context.Context, uuid.UUID) ([]domain.RouteOccupancy, error) {
	return nil, errors.New("occupancy unavailable")
}

type errConsolidation struct{}

func (errConsolidation) GetLatestReliableRouteMetrics(context.Context, uuid.UUID) ([]domain.RouteMetrics, error) {
	return nil, errors.New("consolidation unavailable")
}

type errRoutes struct{}

func (errRoutes) GetActiveRoutesWithPickups(context.Context, uuid.UUID) ([]domain.RouteWithPickups, error) {
	return nil, errors.New("routes unavailable")
}

type errTenants struct{}

func (errTenants) ActiveTenantIDs(context.Context) ([]uuid.UUID, error) {
	return nil, errors.New("tenants unavailable")
}

type errRepo struct {
	fakeRepo
	failOn string
}

func (r *errRepo) CarryForwardState(context.Context, uuid.UUID, []domain.Insight) error {
	if r.failOn == "carry" {
		return errors.New("carry failed")
	}
	return nil
}

func (r *errRepo) InsertBatch(_ context.Context, insights []domain.Insight) error {
	if r.failOn == "insert" {
		return errors.New("insert failed")
	}
	r.insert = true
	r.insights = append(r.insights, insights...)
	return nil
}

func (r *errRepo) ListActive(context.Context, uuid.UUID, domain.InsightFilter) ([]domain.Insight, int64, error) {
	if r.failOn == "list" {
		return nil, 0, errors.New("list failed")
	}
	return nil, 0, nil
}

func TestListInsightsUseCase_nilRepoAndDefaults(t *testing.T) {
	t.Parallel()
	uc := application.NewListInsightsUseCase(nil)
	out, err := uc.Execute(context.Background(), application.ListInsightsInput{
		TenantID: uuid.New(),
		Filter:   domain.InsightFilter{Page: 0, PerPage: 0},
	})
	require.NoError(t, err)
	assert.Empty(t, out.Items)

	repo := &errRepo{failOn: "list"}
	uc2 := application.NewListInsightsUseCase(repo)
	_, err = uc2.Execute(context.Background(), application.ListInsightsInput{TenantID: uuid.New()})
	assert.Error(t, err)
}

func TestGetInsightUseCase_nilRepo(t *testing.T) {
	t.Parallel()
	uc := application.NewGetInsightUseCase(nil)
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New())
	assert.ErrorIs(t, err, domain.ErrInsightNotFound)
}

func TestDismissInsightUseCase_nilRepo(t *testing.T) {
	t.Parallel()
	uc := application.NewDismissInsightUseCase(nil)
	_, err := uc.Execute(context.Background(), application.DismissInsightInput{
		TenantID: uuid.New(), InsightID: uuid.New(), UserID: uuid.New(),
	})
	assert.ErrorIs(t, err, domain.ErrInsightNotFound)
}

func TestUpsertTypeRouteSnoozeUseCase_validation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 30, 12, 0, 0, 0, time.UTC)
	uc := application.NewUpsertTypeRouteSnoozeUseCase(nil, fakeClock{t: now})

	err := uc.Execute(context.Background(), application.UpsertTypeRouteSnoozeInput{
		TenantID: uuid.New(), InsightType: domain.InsightLowOccupancy, RouteID: uuid.Nil,
		SnoozeUntil: now.Add(time.Hour), UserID: uuid.New(),
	})
	assert.ErrorIs(t, err, domain.ErrRouteIDRequired)

	repo := &fakeRepo{}
	ucInvalid := application.NewUpsertTypeRouteSnoozeUseCase(repo, fakeClock{t: now})
	err = ucInvalid.Execute(context.Background(), application.UpsertTypeRouteSnoozeInput{
		TenantID: uuid.New(), InsightType: domain.InsightType("invalid"), RouteID: uuid.New(),
		SnoozeUntil: now.Add(time.Hour), UserID: uuid.New(),
	})
	assert.ErrorIs(t, err, domain.ErrInvalidInsightType)

	uc2 := application.NewUpsertTypeRouteSnoozeUseCase(repo, fakeClock{t: now})
	err = uc2.Execute(context.Background(), application.UpsertTypeRouteSnoozeInput{
		TenantID: uuid.New(), InsightType: domain.InsightGeoOverlap, RouteID: uuid.New(),
		SnoozeUntil: now.Add(-time.Minute), UserID: uuid.New(),
	})
	assert.ErrorIs(t, err, domain.ErrSnoozeInPast)
}

func TestGenerateInsightsUseCase_allDetectors(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	routeLow := uuid.New()
	routeHigh := uuid.New()
	routeA := uuid.New()
	routeB := uuid.New()
	clientID := uuid.New()
	now := time.Date(2026, 5, 30, 8, 0, 0, 0, time.UTC)
	deadline := time.Date(2026, 5, 30, 7, 30, 0, 0, time.UTC)

	repo := &fakeRepo{}
	uc := application.NewGenerateInsightsUseCase(
		fakeConsolidation{metrics: []domain.RouteMetrics{
			{RouteID: routeLow, ClientID: clientID, RouteCode: "R1", CostPerKm: decimal.NewFromFloat(2), UsefulKm: decimal.NewFromInt(10)},
			{RouteID: routeHigh, ClientID: clientID, RouteCode: "R2", CostPerKm: decimal.NewFromFloat(12), UsefulKm: decimal.NewFromInt(10)},
		}},
		fakeOccupancy{occ: []domain.RouteOccupancy{
			{RouteID: routeLow, ClientID: clientID, RouteCode: "R1", ActivePassengers: 2, VehicleCapacity: 20},
			{RouteID: uuid.New(), ClientID: clientID, RouteCode: "R3", ActivePassengers: 1, VehicleCapacity: 10},
		}},
		fakeRoutes{routes: []domain.RouteWithPickups{
			{
				RouteID: routeA, ClientID: clientID, RouteCode: "GA",
				ArrivalDeadline: deadline,
				Pickups: []domain.LatLng{
					{Lat: -23.55, Lng: -46.63}, {Lat: -23.5501, Lng: -46.6301}, {Lat: -23.5502, Lng: -46.6302},
				},
			},
			{
				RouteID: routeB, ClientID: clientID, RouteCode: "GB",
				ArrivalDeadline: deadline,
				Pickups: []domain.LatLng{
					{Lat: -23.55, Lng: -46.63}, {Lat: -23.5501, Lng: -46.6301}, {Lat: -23.5502, Lng: -46.6302},
				},
			},
		}},
		repo,
		nil,
		domain.DefaultThresholds(),
		fakeClock{t: now},
	)
	n, err := uc.Run(context.Background(), tenantID, now)
	require.NoError(t, err)
	assert.Greater(t, n, 0)
	assert.True(t, repo.carry)
	assert.True(t, repo.insert)
}

func TestGenerateInsightsUseCase_readerErrors(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	now := time.Now().UTC()
	repo := &fakeRepo{}

	ucOcc := application.NewGenerateInsightsUseCase(nil, errOccupancy{}, nil, repo, nil, domain.DefaultThresholds(), fakeClock{t: now})
	_, err := ucOcc.Run(context.Background(), tenantID, now)
	assert.Error(t, err)

	ucCons := application.NewGenerateInsightsUseCase(errConsolidation{}, fakeOccupancy{occ: []domain.RouteOccupancy{{
		RouteID: uuid.New(), ClientID: uuid.New(), RouteCode: "X", ActivePassengers: 1, VehicleCapacity: 10,
	}}}, nil, repo, nil, domain.DefaultThresholds(), fakeClock{t: now})
	_, err = ucCons.Run(context.Background(), tenantID, now)
	assert.Error(t, err)

	ucRoutes := application.NewGenerateInsightsUseCase(nil, nil, errRoutes{}, repo, nil, domain.DefaultThresholds(), fakeClock{t: now})
	_, err = ucRoutes.Run(context.Background(), tenantID, now)
	assert.Error(t, err)
}

func TestGenerateInsightsUseCase_repoErrorsAndEmpty(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	now := time.Now().UTC()

	ucNil := application.NewGenerateInsightsUseCase(nil, nil, nil, nil, nil, domain.Thresholds{}, nil)
	n, err := ucNil.Run(context.Background(), tenantID, now)
	require.NoError(t, err)
	assert.Equal(t, 0, n)

	ucEmpty := application.NewGenerateInsightsUseCase(nil, fakeOccupancy{occ: []domain.RouteOccupancy{{
		RouteID: uuid.New(), ClientID: uuid.New(), RouteCode: "OK",
		ActivePassengers: 18, VehicleCapacity: 20,
	}}}, nil, &fakeRepo{}, nil, domain.DefaultThresholds(), fakeClock{t: now})
	n, err = ucEmpty.Run(context.Background(), tenantID, now)
	require.NoError(t, err)
	assert.Equal(t, 0, n)

	repoCarry := &errRepo{failOn: "carry"}
	ucCarry := application.NewGenerateInsightsUseCase(nil, fakeOccupancy{occ: []domain.RouteOccupancy{{
		RouteID: uuid.New(), ClientID: uuid.New(), RouteCode: "LO",
		ActivePassengers: 1, VehicleCapacity: 20,
	}}}, nil, repoCarry, nil, domain.DefaultThresholds(), fakeClock{t: now})
	_, err = ucCarry.Run(context.Background(), tenantID, now)
	assert.Error(t, err)

	repoInsert := &errRepo{failOn: "insert"}
	ucInsert := application.NewGenerateInsightsUseCase(nil, fakeOccupancy{occ: []domain.RouteOccupancy{{
		RouteID: uuid.New(), ClientID: uuid.New(), RouteCode: "LO",
		ActivePassengers: 1, VehicleCapacity: 20,
	}}}, nil, repoInsert, nil, domain.DefaultThresholds(), fakeClock{t: now})
	_, err = ucInsert.Run(context.Background(), tenantID, now)
	assert.Error(t, err)
}

func TestGenerateInsightsUseCase_runForAllTenants(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()

	ucNilTenants := application.NewGenerateInsightsUseCase(nil, nil, nil, &fakeRepo{}, nil, domain.DefaultThresholds(), fakeClock{t: now})
	n, err := ucNilTenants.RunForAllTenants(context.Background(), now)
	require.NoError(t, err)
	assert.Equal(t, 0, n)

	ucErr := application.NewGenerateInsightsUseCase(nil, nil, nil, &fakeRepo{}, errTenants{}, domain.DefaultThresholds(), fakeClock{t: now})
	_, err = ucErr.RunForAllTenants(context.Background(), now)
	assert.Error(t, err)
}

func TestGenerationTicker_lifecycle(t *testing.T) {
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

	var nilTicker *application.GenerationTicker
	nilTicker.Start(context.Background())
	nilTicker.Stop()
	n, err := nilTicker.RunOnce(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 0, n)

	ticker := application.NewGenerationTicker(uc, 0)
	ctx, cancel := context.WithCancel(context.Background())
	ticker.Start(ctx)
	ticker.Stop()
	ticker.Stop()
	cancel()

	ticker2 := application.NewGenerationTicker(uc, time.Millisecond)
	n, err = ticker2.RunOnce(context.Background())
	require.NoError(t, err)
	assert.Greater(t, n, 0)
}

func TestNewGenerateInsightsUseCase_defaultThresholds(t *testing.T) {
	t.Parallel()
	uc := application.NewGenerateInsightsUseCase(nil, nil, nil, nil, nil, domain.Thresholds{}, nil)
	require.NotNil(t, uc)
}
