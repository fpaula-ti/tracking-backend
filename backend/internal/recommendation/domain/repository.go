package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// InsightRepository persists and queries materialized insights.
type InsightRepository interface {
	ListActive(ctx context.Context, tenantID uuid.UUID, filter InsightFilter) ([]Insight, int64, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (Insight, error)
	InsertBatch(ctx context.Context, insights []Insight) error
	Dismiss(ctx context.Context, tenantID, id, userID uuid.UUID, note string) (Insight, error)
	Snooze(ctx context.Context, tenantID, id uuid.UUID, until time.Time, userID uuid.UUID) (Insight, error)
	UpsertTypeRouteSnooze(ctx context.Context, snooze TypeRouteSnooze) error
	ActiveTypeRouteSnoozes(ctx context.Context, tenantID uuid.UUID) ([]TypeRouteSnooze, error)
	CarryForwardState(ctx context.Context, tenantID uuid.UUID, candidates []Insight) error
}

// FuelEfficiencyReader reads route km/L metrics for insight generation.
type FuelEfficiencyReader interface {
	ListRouteKmPerLiter(ctx context.Context, tenantID uuid.UUID, from, until time.Time) ([]RouteFuelMetrics, error)
}

type RouteFuelMetrics struct {
	RouteID        uuid.UUID
	VehicleID      uuid.UUID
	RouteCode      string
	KmPerLiter     float64
	UsefulKm       float64
	LowReliability bool
}

// OccupancyReader reads current active passenger counts and vehicle capacity (D2).
type OccupancyReader interface {
	GetActiveRouteOccupancy(ctx context.Context, tenantID uuid.UUID) ([]RouteOccupancy, error)
}

// RouteReader loads published routes with pickup coordinates for geo_overlap (M08).
type RouteReader interface {
	GetActiveRoutesWithPickups(ctx context.Context, tenantID uuid.UUID) ([]RouteWithPickups, error)
}

// TenantLister returns active tenant IDs for batch generation.
type TenantLister interface {
	ActiveTenantIDs(ctx context.Context) ([]uuid.UUID, error)
}

// Clock abstracts time for tests.
type Clock interface {
	Now() time.Time
}
