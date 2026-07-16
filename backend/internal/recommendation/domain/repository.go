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

// ConsolidationReader reads reliable route metrics from latest completed snapshot (M13).
type ConsolidationReader interface {
	GetLatestReliableRouteMetrics(ctx context.Context, tenantID uuid.UUID) ([]RouteMetrics, error)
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
