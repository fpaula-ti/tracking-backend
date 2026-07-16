package domain

import (
	"time"

	"github.com/google/uuid"
)

// MarkerStatus is semantic for UI color (mapped to green / red client-side).
type MarkerStatus string

const (
	MarkerStatusOK     MarkerStatus = "ok"
	MarkerStatusAtRisk MarkerStatus = "at_risk"
)

// LiveSnapshot aggregates vehicles + executions for one operational date.
type LiveSnapshot struct {
	OperationalDate string
	GeneratedAt     time.Time
	Vehicles        []VehicleMarker
	Executions      []ExecutionSummary
}
type VehicleMarker struct {
	RouteExecutionID uuid.UUID
	VehicleID        uuid.UUID
	VehicleLabel     string
	Lat              *float64
	Lng              *float64
	RecordedAt       *time.Time
	Stale            bool
	MarkerStatus     MarkerStatus
}

// ExecutionSummary is one execution row for office board (counts only — RN-10.3).
type ExecutionSummary struct {
	RouteExecutionID uuid.UUID
	RouteID          uuid.UUID
	RouteName        string
	RouteCode        string
	Direction        string
	Status           string
	BoardedCount     int64
	AbsentCount      int64
	PendingCount     int64
	StartedAt        *time.Time
	EndedAt          *time.Time
}

// ExecutionRow is denormal join read from Postgres.
type ExecutionRow struct {
	RouteExecutionID uuid.UUID
	RouteID          uuid.UUID
	Direction        string
	Status           string
	StartedAt        *time.Time
	EndedAt          *time.Time
	VehicleID        uuid.UUID

	RouteName string
	RouteCode string

	EncodedPolyline *string
	HourDeadline    int32
	MinDeadline     int32
	SecDeadline     int32

	VehicleLabel string

	BoardedCount      int64
	AbsentCount       int64
	PassengersOnRoute int64
}

// RouteBoardRow is per (execution × pickup_point) drill-down aggregation.
type RouteBoardRow struct {
	RouteExecutionID uuid.UUID
	PickupPointID    uuid.UUID
	SequenceOrder    int32
	BoardedCount     int64
	AbsentCount      int64
	PassengersAtStop int64
}

// LastKnownPosition mirrors vehicle_live_position row (speed km/h).
type LastKnownPosition struct {
	Lat                 float64
	Lng                 float64
	RecordedAt          time.Time
	SpeedKmh            *float64
	Heading             *float64
	RouteExecutionIDStr *string
}
