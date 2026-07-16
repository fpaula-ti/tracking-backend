package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// DashboardRepository aggregates read-only data from modules 13, 14 and 15.
type DashboardRepository interface {
	GetExecutiveSummary(ctx context.Context, tenantID uuid.UUID, from, to time.Time, includeLowReliability bool) (ExecutiveSummary, error)
	GetTopRoutesByCost(ctx context.Context, tenantID uuid.UUID, from, to time.Time, limit int, includeLowReliability bool) ([]RouteRanking, error)
	GetRecommendationCounts(ctx context.Context, tenantID uuid.UUID) (RecommendationCounts, error)
	GetPotentialSavingsSources(ctx context.Context, tenantID uuid.UUID, from, to time.Time, limit, offset int) (SavingsSourcesPage, error)
	GetCnhAlerts(ctx context.Context, tenantID uuid.UUID, limit int) (CnhAlertsSnapshot, error)
	GetFuelEfficiency(ctx context.Context, tenantID uuid.UUID, from, to time.Time, limit int, includeLowReliability bool) (FuelEfficiencySnapshot, error)
}
