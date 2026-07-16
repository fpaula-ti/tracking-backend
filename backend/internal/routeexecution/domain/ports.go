package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// TenantStatusReader blocks operations when tenant is suspended.
type TenantStatusReader interface {
	GetTenantStatus(ctx context.Context, tenantID uuid.UUID) (string, error)
}

// TenantTimezoneReader loads IANA TZ for operational date normalization.
type TenantTimezoneReader interface {
	GetTenantTimezone(ctx context.Context, tenantID uuid.UUID) (string, error)
}

// RouteOperabilityGate enforces RN-09 pre-create / route_start checks via module 08 rules.
type RouteOperabilityGate interface {
	AssertOperableForExecutionStart(ctx context.Context, tenantID, routeID uuid.UUID) error
}

// RoutePublishedSnapshotReader exposes published_route_version needed at route_start.
type RoutePublishedSnapshotReader interface {
	GetPublishedVersion(ctx context.Context, tenantID, routeID uuid.UUID) (int, error)
}

// DriverBrief is minimal identity for execution checks (module 06).
type DriverBrief struct {
	ID      uuid.UUID
	UserID  uuid.UUID // Cognito/backend user linked to driver (FCM device tokens).
	Status  string    // active | inactive (string keeps domain free of foreign enums)
	BaseLat *float64
	BaseLng *float64
}

// DriverReader resolves tenant-scoped drivers.
type DriverReader interface {
	GetByID(ctx context.Context, tenantID, driverID uuid.UUID) (*DriverBrief, error)
	GetByUserID(ctx context.Context, tenantID, userID uuid.UUID) (*DriverBrief, error)
}

// VehicleBrief is minimal vehicle projection (module 05).
type VehicleBrief struct {
	ID     uuid.UUID
	Status string // active | maintenance | inactive
}

// VehicleReader loads vehicles for eligibility checks.
type VehicleReader interface {
	GetByID(ctx context.Context, tenantID, vehicleID uuid.UUID) (*VehicleBrief, error)
}

// PassengerPickupReader validates passengers and pickup stops against a route.
type PassengerPickupReader interface {
	GetPassengerRouteID(ctx context.Context, tenantID, passengerID uuid.UUID) (uuid.UUID, error)
	PickupBelongsToRoute(ctx context.Context, tenantID, pickupPointID, routeID uuid.UUID) (bool, error)
}

// JourneyRepository persists driver journeys.
type JourneyRepository interface {
	InsertJourney(ctx context.Context, j *DriverJourney) error
	GetJourneyByID(ctx context.Context, tenantID, journeyID uuid.UUID) (*DriverJourney, error)
	GetActiveForDriver(ctx context.Context, tenantID, driverID uuid.UUID) (*DriverJourney, error)
	GetByDriverAndDate(ctx context.Context, tenantID, driverID uuid.UUID, operationalDate time.Time) (*DriverJourney, error)
	Close(ctx context.Context, tenantID uuid.UUID, id uuid.UUID, endedAt time.Time, endLat, endLng *float64) (*DriverJourney, error)
	HasInProgressExecutions(ctx context.Context, tenantID, journeyID uuid.UUID) (bool, error)
}

// ExecutionListFilter is used by admin listing.
type ExecutionListFilter struct {
	TenantID        uuid.UUID
	OperationalDate *time.Time
	DriverID        *uuid.UUID
	Status          *RouteExecutionStatus
	Page            int
	PerPage         int
}

// RouteExecutionUpdate merges nullable fields into a route execution row (COALESCE-safe in SQL).
type RouteExecutionUpdate struct {
	Status RouteExecutionStatus

	SetStartedAt bool
	StartedAt    *time.Time

	SetEndedAt bool
	EndedAt    *time.Time

	SetRoutePublishedVersion bool
	RoutePublishedVersion    *int
}

// RouteExecutionRepository persists route execution rows.
type RouteExecutionRepository interface {
	InsertExecution(ctx context.Context, x *RouteExecution) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*RouteExecution, error)
	PatchExecution(ctx context.Context, tenantID, id uuid.UUID, u RouteExecutionUpdate) (*RouteExecution, error)
	UpdateAssignment(ctx context.Context, tenantID, id uuid.UUID, driverID uuid.UUID, status RouteExecutionStatus) (*RouteExecution, error)

	ListForDriverOperationalDate(ctx context.Context, tenantID, driverID uuid.UUID, operationalDate time.Time) ([]RouteExecution, error)
	// ListOpenInterruptedContingencyForOperationalDate returns executions in interrupted_contingency on the given
	// operational day with no continuation row (contingencia_ref pointing to the origin). Used so any driver with
	// an active journey can see routes available to assume (RN-17.19).
	ListOpenInterruptedContingencyForOperationalDate(ctx context.Context, tenantID uuid.UUID, operationalDate time.Time) ([]RouteExecution, error)
	ListAdmin(ctx context.Context, filter ExecutionListFilter) ([]RouteExecution, int, error)

	HasContinuationInFlight(ctx context.Context, tenantID uuid.UUID, origExecutionID uuid.UUID) (bool, error)

	// GetInProgressForJourney returns the single in_progress execution under the journey, if any (module 11 telemetry vehicle resolution).
	GetInProgressForJourney(ctx context.Context, tenantID, journeyID uuid.UUID) (*RouteExecution, error)

	// GetLatestForJourney returns the most recent route execution for the journey (any status), for module 12 vehicle fallback when none is in_progress.
	GetLatestForJourney(ctx context.Context, tenantID, journeyID uuid.UUID) (*RouteExecution, error)
}

// ExecutionEventRepository appends operational events with idempotent lookup.
type ExecutionEventRepository interface {
	FindByClientEventID(ctx context.Context, tenantID, clientEventID uuid.UUID) (*ExecutionEvent, error)
	InsertEvent(ctx context.Context, ev *ExecutionEvent) error
	// ListPassengerIDsBoardingResolvedForExecution returns passengers with passenger_boarded or passenger_absent on the given execution (RN-17.18 continuation filter).
	ListPassengerIDsBoardingResolvedForExecution(ctx context.Context, tenantID, routeExecutionID uuid.UUID) ([]uuid.UUID, error)
}

// TelemetryMetricsNotifier enqueues async GPS km computation after lifecycle events (implemented by M11).
type TelemetryMetricsNotifier interface {
	EnqueueRouteExecutionEnded(ctx context.Context, tenantID, routeExecutionID uuid.UUID)
	EnqueueJourneyEnded(ctx context.Context, tenantID, journeyID uuid.UUID)
}
