package domain

import (
	"time"

	"github.com/google/uuid"
)

const CurrencyBRL = "BRL"

// ExecutiveSummary aggregates operational KPIs for a period.
type ExecutiveSummary struct {
	PeriodStart               time.Time
	PeriodEnd                 time.Time
	IncludeLowReliability     bool
	TotalKm                   float64
	AvgKmPerRoute             float64
	FleetAvgOccupancyPct      *float64
	// Deprecated: kept for backward-compatible repo scans during migration.
	TotalCost                 float64
	AvgCostPerKm              float64
	ConsolidationSnapshotID   *uuid.UUID
	Currency                  string
}

// RouteRanking is one row in the top routes by km widget.
type RouteRanking struct {
	RouteID   uuid.UUID
	RouteName string
	TotalKm   float64
	Rank      int
	// Deprecated: alias of TotalKm for legacy callers.
	TotalCost float64
}

// RecommendationCounts holds open insight counts grouped by severity.
type RecommendationCounts struct {
	OpenBySeverity map[string]int
}

// SavingsSource documents a simulation-based potential fuel savings estimate (RN-19.1).
type SavingsSource struct {
	SimulationID         uuid.UUID
	Title                string
	CreatedAt            time.Time
	EstimatedLitersSaved *float64
	DeltaKm              *float64
	AssumptionsRef       string
}

// PaginationResult is shared pagination metadata for list endpoints.
type PaginationResult struct {
	Page       int
	PerPage    int
	Total      int64
	TotalPages int
}

// SavingsSourcesPage is a paginated list of savings sources.
type SavingsSourcesPage struct {
	Items      []SavingsSource
	Pagination PaginationResult
}

// FuelEfficiencyRouteDeviation is a route ranked by km real vs planned deviation.
type FuelEfficiencyRouteDeviation struct {
	RouteID               uuid.UUID
	RouteName             string
	ConsumptionKmPerLiter float64
	RealVsPlannedKmPct    float64
	DeviationFrom100Pct   float64
	Rank                  int
}

// FuelEfficiencySnapshot aggregates fuel balance KPIs from the latest consolidation in period.
type FuelEfficiencySnapshot struct {
	PeriodStart               time.Time
	PeriodEnd                 time.Time
	IncludeLowReliability     bool
	ConsolidationSnapshotID   *uuid.UUID
	FleetAvgKmPerLiter        float64
	TotalLitersAllocated      float64
	TotalUsefulKm             float64
	TopDeviationRoutes        []FuelEfficiencyRouteDeviation
}
