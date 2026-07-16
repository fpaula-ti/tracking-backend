package domain

import (
	"time"

	"github.com/google/uuid"
)

// GpsQuality classifies trail density for consolidation reliability.
type GpsQuality string

const (
	GpsQualityGood        GpsQuality = "good"
	GpsQualitySparse      GpsQuality = "sparse"
	GpsQualityUnavailable GpsQuality = "unavailable"
)

// RouteExecutionGpsMetrics is the frozen useful-km snapshot for one execution.
type RouteExecutionGpsMetrics struct {
	RouteExecutionID  uuid.UUID
	TenantID          uuid.UUID
	UsefulKm          *float64
	UsefulKmEstimated bool
	PointCount        *int
	Quality           GpsQuality
	AlgorithmVersion  string
	ComputedAt        *time.Time
	FinalizedAt       *time.Time
}

// JourneyVehicleGpsMetrics aggregates useful and dead km for one vehicle on a driver journey.
type JourneyVehicleGpsMetrics struct {
	ID               uuid.UUID
	TenantID         uuid.UUID
	JourneyID        uuid.UUID
	VehicleID        uuid.UUID
	UsefulKm         float64
	DeadKm           float64
	PointCount       *int
	Quality          GpsQuality
	AlgorithmVersion string
	ComputedAt       *time.Time
	FinalizedAt      *time.Time
}

// ExecutionTrailWindow defines the time range and vehicle for trail queries.
type ExecutionTrailWindow struct {
	TenantID         uuid.UUID
	RouteExecutionID uuid.UUID
	JourneyID        uuid.UUID
	VehicleID        uuid.UUID
	StartedAt        time.Time
	EndedAt          time.Time
	Status           string
	EstimatedKm      *float64
}
