package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

const PositionStaleThreshold = 2 * time.Minute

// RouteExecutionSnapshot is the active execution row for a passenger route (module 09).
type RouteExecutionSnapshot struct {
	ID                 uuid.UUID
	Status             string
	Direction          string
	EffectiveVehicleID uuid.UUID
}

// VehiclePositionSnapshot mirrors vehicle_live_position (modules 10/11).
type VehiclePositionSnapshot struct {
	Lat        float64
	Lng        float64
	RecordedAt time.Time
	SpeedKmh   *float64
}

// RouteExecutionReader loads execution + collection state for passenger route-status.
type RouteExecutionReader interface {
	OperationalDateForTenant(ctx context.Context, tenantID uuid.UUID) (string, error)
	GetActiveForRoute(ctx context.Context, tenantID, routeID uuid.UUID, operationalDate string) (*RouteExecutionSnapshot, error)
	GetPassengerCollectionStatus(ctx context.Context, tenantID, routeExecutionID, passengerID uuid.UUID) (string, error)
}

// VehiclePositionReader reads last known vehicle GPS for ETA/map.
type VehiclePositionReader interface {
	GetLastPosition(ctx context.Context, tenantID, vehicleID uuid.UUID) (*VehiclePositionSnapshot, error)
}
