package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/dashboard/application"
	dashdomain "github.com/FlavioVilaca/tracking/internal/dashboard/domain"
)

type fakeDashboardRepo struct {
	summary         dashdomain.ExecutiveSummary
	topRoutes       []dashdomain.RouteRanking
	recommendations dashdomain.RecommendationCounts
	savingsPage     dashdomain.SavingsSourcesPage
	err             error
	lastTopLimit    int
	lastLimit       int
	lastOffset      int
}

func (f *fakeDashboardRepo) GetExecutiveSummary(context.Context, uuid.UUID, time.Time, time.Time, bool) (dashdomain.ExecutiveSummary, error) {
	if f.err != nil {
		return dashdomain.ExecutiveSummary{}, f.err
	}
	return f.summary, nil
}

func (f *fakeDashboardRepo) GetTopRoutesByCost(_ context.Context, _ uuid.UUID, _, _ time.Time, limit int, _ bool) ([]dashdomain.RouteRanking, error) {
	f.lastTopLimit = limit
	if f.err != nil {
		return nil, f.err
	}
	return f.topRoutes, nil
}

func (f *fakeDashboardRepo) GetRecommendationCounts(context.Context, uuid.UUID) (dashdomain.RecommendationCounts, error) {
	if f.err != nil {
		return dashdomain.RecommendationCounts{}, f.err
	}
	return f.recommendations, nil
}

func (f *fakeDashboardRepo) GetPotentialSavingsSources(_ context.Context, _ uuid.UUID, _, _ time.Time, limit, offset int) (dashdomain.SavingsSourcesPage, error) {
	f.lastLimit = limit
	f.lastOffset = offset
	if f.err != nil {
		return dashdomain.SavingsSourcesPage{}, f.err
	}
	return f.savingsPage, nil
}

func (f *fakeDashboardRepo) GetCnhAlerts(context.Context, uuid.UUID, int) (dashdomain.CnhAlertsSnapshot, error) {
	if f.err != nil {
		return dashdomain.CnhAlertsSnapshot{}, f.err
	}
	return dashdomain.CnhAlertsSnapshot{}, nil
}

func (f *fakeDashboardRepo) GetFuelEfficiency(context.Context, uuid.UUID, time.Time, time.Time, int, bool) (dashdomain.FuelEfficiencySnapshot, error) {
	if f.err != nil {
		return dashdomain.FuelEfficiencySnapshot{}, f.err
	}
	return dashdomain.FuelEfficiencySnapshot{}, nil
}

func TestGetSummaryUseCase_Execute_InvalidPeriod(t *testing.T) {
	t.Parallel()
	uc := application.NewGetSummaryUseCase(&fakeDashboardRepo{})
	_, err := uc.Execute(context.Background(), application.GetSummaryInput{
		TenantID:    uuid.New(),
		PeriodStart: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
		PeriodEnd:   time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	})
	require.ErrorIs(t, err, dashdomain.ErrInvalidPeriod)
}

func TestGetSummaryUseCase_Execute_Delegates(t *testing.T) {
	t.Parallel()
	want := dashdomain.ExecutiveSummary{TotalCost: 123.45, Currency: dashdomain.CurrencyBRL}
	uc := application.NewGetSummaryUseCase(&fakeDashboardRepo{summary: want})
	got, err := uc.Execute(context.Background(), application.GetSummaryInput{
		TenantID:    uuid.New(),
		PeriodStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		PeriodEnd:   time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	require.InDelta(t, 123.45, got.TotalCost, 0.001)
}

func TestGetTopRoutesUseCase_Execute_DefaultLimit(t *testing.T) {
	t.Parallel()
	repo := &fakeDashboardRepo{}
	uc := application.NewGetTopRoutesUseCase(repo)
	_, err := uc.Execute(context.Background(), application.GetTopRoutesInput{
		TenantID:    uuid.New(),
		PeriodStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		PeriodEnd:   time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
		Limit:       0,
	})
	require.NoError(t, err)
	require.Equal(t, 5, repo.lastTopLimit)
}

func TestGetRecommendationsSnapshotUseCase_Execute(t *testing.T) {
	t.Parallel()
	want := dashdomain.RecommendationCounts{OpenBySeverity: map[string]int{"warning": 2}}
	uc := application.NewGetRecommendationsSnapshotUseCase(&fakeDashboardRepo{recommendations: want})
	got, err := uc.Execute(context.Background(), uuid.New())
	require.NoError(t, err)
	require.Equal(t, 2, got.OpenBySeverity["warning"])
}

func TestListPotentialSavingsSourcesUseCase_Execute(t *testing.T) {
	t.Parallel()
	want := dashdomain.SavingsSourcesPage{
		Items: []dashdomain.SavingsSource{{Title: "Merge A+B"}},
		Pagination: dashdomain.PaginationResult{Page: 1, PerPage: 25, Total: 1, TotalPages: 1},
	}
	uc := application.NewListPotentialSavingsSourcesUseCase(&fakeDashboardRepo{savingsPage: want})
	got, err := uc.Execute(context.Background(), application.ListPotentialSavingsSourcesInput{
		TenantID:    uuid.New(),
		PeriodStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		PeriodEnd:   time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
		Page:        1,
		PerPage:     25,
	})
	require.NoError(t, err)
	require.Len(t, got.Items, 1)
	require.Equal(t, "Merge A+B", got.Items[0].Title)
}

func TestUseCases_Misconfigured(t *testing.T) {
	t.Parallel()
	_, err := application.NewGetSummaryUseCase(nil).Execute(context.Background(), application.GetSummaryInput{})
	require.ErrorIs(t, err, application.ErrUseCaseMisconfigured)
	_, err = application.NewGetTopRoutesUseCase(nil).Execute(context.Background(), application.GetTopRoutesInput{})
	require.ErrorIs(t, err, application.ErrUseCaseMisconfigured)
	_, err = application.NewGetRecommendationsSnapshotUseCase(nil).Execute(context.Background(), uuid.New())
	require.ErrorIs(t, err, application.ErrUseCaseMisconfigured)
	_, err = application.NewListPotentialSavingsSourcesUseCase(nil).Execute(context.Background(), application.ListPotentialSavingsSourcesInput{})
	require.ErrorIs(t, err, application.ErrUseCaseMisconfigured)
}

func TestGetTopRoutesUseCase_Execute_ClampLimit(t *testing.T) {
	t.Parallel()
	repo := &fakeDashboardRepo{}
	uc := application.NewGetTopRoutesUseCase(repo)
	_, err := uc.Execute(context.Background(), application.GetTopRoutesInput{
		TenantID:    uuid.New(),
		PeriodStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		PeriodEnd:   time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
		Limit:       99,
	})
	require.NoError(t, err)
	require.Equal(t, 20, repo.lastTopLimit)
}

func TestListPotentialSavingsSourcesUseCase_Execute_PaginationDefaults(t *testing.T) {
	t.Parallel()
	repo := &fakeDashboardRepo{}
	uc := application.NewListPotentialSavingsSourcesUseCase(repo)
	_, err := uc.Execute(context.Background(), application.ListPotentialSavingsSourcesInput{
		TenantID:    uuid.New(),
		PeriodStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		PeriodEnd:   time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
		Page:        0,
		PerPage:     0,
	})
	require.NoError(t, err)
	require.Equal(t, 25, repo.lastLimit)
	require.Equal(t, 0, repo.lastOffset)
}

func TestListPotentialSavingsSourcesUseCase_Execute_InvalidPeriod(t *testing.T) {
	t.Parallel()
	uc := application.NewListPotentialSavingsSourcesUseCase(&fakeDashboardRepo{})
	_, err := uc.Execute(context.Background(), application.ListPotentialSavingsSourcesInput{
		TenantID:    uuid.New(),
		PeriodStart: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
		PeriodEnd:   time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	})
	require.ErrorIs(t, err, dashdomain.ErrInvalidPeriod)
}
