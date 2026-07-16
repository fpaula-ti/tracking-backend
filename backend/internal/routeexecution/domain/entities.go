package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// DriverJourney aggregates the driver's operational day envelope.
type DriverJourney struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	DriverID        uuid.UUID
	OperationalDate time.Time // date-only in tenant TZ stored as DATE
	Status          JourneyStatus
	StartedAt       time.Time
	StartLat        *float64
	StartLng        *float64
	EndedAt         *time.Time
	EndLat          *float64
	EndLng          *float64
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// RouteExecution is one concrete run instance for a route.
type RouteExecution struct {
	ID                    uuid.UUID
	TenantID              uuid.UUID
	JourneyID             uuid.UUID
	RouteID               uuid.UUID
	OperationalDate       time.Time
	Direction             RouteExecutionDirection
	EffectiveVehicleID    uuid.UUID
	EffectiveDriverID     uuid.UUID
	Status                RouteExecutionStatus
	StartedAt             *time.Time
	EndedAt               *time.Time
	RoutePublishedVersion *int
	ContingenciaRef       *uuid.UUID
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

// ExecutionEvent is an appended operational signal (GPS lives in telemetry module).
type ExecutionEvent struct {
	ID               uuid.UUID
	TenantID         uuid.UUID
	JourneyID        *uuid.UUID
	RouteExecutionID *uuid.UUID
	EventType        ExecutionEventType
	PassengerID      *uuid.UUID
	PickupPointID    *uuid.UUID
	Payload          json.RawMessage
	ClientEventID    uuid.UUID
	DeviceOccurredAt time.Time
	ReceivedAt       time.Time
}
