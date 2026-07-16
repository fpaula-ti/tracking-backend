package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// TelemetryPoint is one GPS reading for ingest (canonical speed unit: km/h).
type TelemetryPoint struct {
	RecordedAt       time.Time
	Lat              float64
	Lng              float64
	AccuracyM        *float64
	SpeedKmh         *float64
	Heading          *float64
	RouteExecutionID *uuid.UUID
}

// IngestResult is returned after processing a telemetry batch at application layer.
type IngestResult struct {
	VehicleID     uuid.UUID
	JourneyID     uuid.UUID
	AcceptedCount int
	DroppedCount  int
}

var (
	ErrNoActiveJourney            = errors.New("no active journey for driver")
	ErrTelemetryVehicleUnresolved = errors.New("cannot resolve vehicle for telemetry ingest")
	ErrDriverProfileNotLinked     = errors.New("driver profile not linked to this token")
	ErrInvalidCoordinates         = errors.New("invalid latitude or longitude")
	ErrInvalidRecordedAt          = errors.New("invalid recorded_at")
)

// IngestMode controls whether ingest updates live cache, trail, or both.
type IngestMode string

const (
	IngestModeLiveAndTrail IngestMode = "live_and_trail"
	IngestModeTrailOnly    IngestMode = "trail_only"
)

// OperationalContext is the resolved driver-day envelope for telemetry ingest.
type OperationalContext struct {
	JourneyID uuid.UUID
	VehicleID uuid.UUID
	Mode      IngestMode
	// IgnoreTrailAtOrBefore: in trail-only mode, drop points with recorded_at <= this instant
	// (late GPS batches after route_end must not extend the execution trail).
	IgnoreTrailAtOrBefore *time.Time
}

type DriverProfile struct {
	ID uuid.UUID
}

// DriverProfileReader resolves the authenticated user to the telemetry module's local driver projection.
type DriverProfileReader interface {
	GetByUserID(ctx context.Context, tenantID, userID uuid.UUID) (*DriverProfile, error)
}

// LivePositionStore upserts the current GPS state per vehicle with atomic RN-11.7 gap enforcement.
type LivePositionStore interface {
	UpsertIfNewer(
		ctx context.Context,
		tenantID, vehicleID, journeyID uuid.UUID,
		point TelemetryPoint,
		receivedAt time.Time,
		minGap time.Duration,
	) (accepted bool, err error)
	Delete(ctx context.Context, tenantID, vehicleID uuid.UUID) error
}

// TrailStore appends accepted GPS points to the historical trail.
type TrailStore interface {
	AppendBatch(
		ctx context.Context,
		tenantID, vehicleID, journeyID uuid.UUID,
		points []TelemetryPoint,
		receivedAts []time.Time,
	) error
}

// OperationalContextReader resolves RN-11.6 + vehicle for RN-11.1 / RN-09.13.
type OperationalContextReader interface {
	ResolveOperationalContext(ctx context.Context, tenantID, driverID uuid.UUID) (OperationalContext, error)
}

// TrailGapReader returns the latest trail timestamp for RN-11.7 between batches (dead-km segments).
type TrailGapReader interface {
	LastTrailRecordedAt(ctx context.Context, tenantID, vehicleID uuid.UUID) (*time.Time, error)
}

// ExecutionBelongs validates optional route_execution_id (RN-11.9).
type ExecutionAffinityChecker interface {
	ExecutionBelongsToDriverJourney(ctx context.Context, tenantID, driverID, journeyID, routeExecutionID uuid.UUID) bool
}

// TrailQueryReader loads GPS trail points for distance computation.
type TrailQueryReader interface {
	ListTrailPoints(
		ctx context.Context,
		tenantID, vehicleID uuid.UUID,
		from, to time.Time,
	) ([]TrailPoint, error)
}

// ExecutionContextReader loads route execution windows from M09 (anti-corruption adapter).
type ExecutionContextReader interface {
	GetExecutionTrailWindow(ctx context.Context, tenantID, routeExecutionID uuid.UUID) (*ExecutionTrailWindow, error)
	ListExecutionTrailWindowsForJourney(ctx context.Context, tenantID, journeyID uuid.UUID) ([]ExecutionTrailWindow, error)
	GetJourneyTrailWindow(ctx context.Context, tenantID, journeyID uuid.UUID) (*JourneyTrailWindow, error)
}

// JourneyTrailWindow defines the driver journey envelope for dead-km calculation.
type JourneyTrailWindow struct {
	TenantID  uuid.UUID
	JourneyID uuid.UUID
	StartedAt time.Time
	EndedAt   time.Time
}

// RouteExecutionGpsMetricsStore persists frozen useful-km per execution.
type RouteExecutionGpsMetricsStore interface {
	UpsertRouteExecutionMetrics(ctx context.Context, m RouteExecutionGpsMetrics) error
	GetRouteExecutionMetrics(ctx context.Context, tenantID, routeExecutionID uuid.UUID) (*RouteExecutionGpsMetrics, error)
	FinalizeRouteExecutionMetrics(ctx context.Context, tenantID, routeExecutionID uuid.UUID, at time.Time) error
}

// JourneyVehicleGpsMetricsStore persists dead-km aggregates per vehicle/journey.
type JourneyVehicleGpsMetricsStore interface {
	UpsertJourneyVehicleMetrics(ctx context.Context, m JourneyVehicleGpsMetrics) error
}
