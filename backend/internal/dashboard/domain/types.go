package domain

import (
	"time"

	"github.com/google/uuid"
)

const CurrencyBRL = "BRL"

// ExecutiveSummary aggregates consolidation KPIs for a period.
type ExecutiveSummary struct {
	PeriodStart               time.Time
	PeriodEnd                 time.Time
	IncludeLowReliability     bool
	ConsolidationSnapshotID   *uuid.UUID
	TotalCost                 float64
	AvgCostPerKm              float64
	FleetAvgOccupancyPct      *float64
	Currency                  string
}

// RouteRanking is one row in the top routes by cost widget.
type RouteRanking struct {
	RouteID   uuid.UUID
	RouteName string
	TotalCost float64
	Rank      int
}

// RecommendationCounts holds open insight counts grouped by severity.
type RecommendationCounts struct {
	OpenBySeverity map[string]int
}

// SavingsSource documents a simulation-based potential savings estimate (RN-19.1).
type SavingsSource struct {
	SimulationID           uuid.UUID
	Title                  string
	CreatedAt              time.Time
	EstimatedSavingsAmount float64
	CurrencyCode           string
	AssumptionsRef         string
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

// CnhAlertDriver is one driver flagged for CNH expiry on the dashboard.
type CnhAlertDriver struct {
	DriverID          uuid.UUID
	Name              string
	CNHNumber         *string
	CNHExpiry         string
	CNHStatus         string
	CNHDaysUntilExpiry *int
}

// CnhAlertsSnapshot aggregates CNH alert counts and critical drivers (active only).
type CnhAlertsSnapshot struct {
	ExpiredCount  int
	ExpiringCount int
	Drivers       []CnhAlertDriver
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
