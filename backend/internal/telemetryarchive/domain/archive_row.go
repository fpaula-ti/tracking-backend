package domain

import (
	"time"

	"github.com/google/uuid"
)

// ArchiveRow mirrors vehicle_telemetry_points for Parquet export.
type ArchiveRow struct {
	ID               uuid.UUID
	TenantID         uuid.UUID
	VehicleID        uuid.UUID
	JourneyID        uuid.UUID
	RouteExecutionID *uuid.UUID
	RecordedAt       time.Time
	ReceivedAt       time.Time
	Lat              float64
	Lng              float64
	AccuracyM        *float64
	SpeedKmh         *float64
	Heading          *float64
}

// RowCursor supports keyset pagination over trail rows.
type RowCursor struct {
	RecordedAt time.Time
	VehicleID  uuid.UUID
	ID         uuid.UUID
}

// EligibleDay is one (tenant, UTC day) with data before the archive cutoff.
type EligibleDay struct {
	TenantID uuid.UUID
	Day      time.Time // UTC midnight
}
