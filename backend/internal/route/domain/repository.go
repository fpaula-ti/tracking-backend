package domain

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
)

// RouteRepository persists routes.
type RouteRepository interface {
	ValidateRouteAssignments(ctx context.Context, tenantID, carrierID, vehicleID, driverID uuid.UUID) error
	Create(ctx context.Context, r *Route) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Route, error)
	List(ctx context.Context, filter RouteFilter) ([]Route, int, error)
	Update(ctx context.Context, r *Route) error
	UpdateGeometry(ctx context.Context, tenantID, id uuid.UUID, polyline string, distanceKm float64, durationMin int, clearDurationOverride bool) error
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status RouteStatus) error
	ApproveDurationOverride(ctx context.Context, tenantID, id, approvedBy uuid.UUID) error
	Publish(ctx context.Context, tenantID, id uuid.UUID, snapshot json.RawMessage) error
	HasActiveExecutions(ctx context.Context, tenantID, id uuid.UUID) (bool, error)

	SetOperationalStatus(ctx context.Context, tenantID, routeID uuid.UUID, status OperationalStatus) error
	ListRoutesPendingInactive(ctx context.Context, limit int) ([]PendingRoute, error)
	NextInternalCodeSequence(ctx context.Context, tenantID, carrierID uuid.UUID) (int, error)

	SetApprovalStatus(ctx context.Context, tenantID, routeID uuid.UUID, status ApprovalStatus) error
}

// TenantConfigReader reads tenant_configs (module 01).
type TenantConfigReader interface {
	GetConfig(ctx context.Context, tenantID uuid.UUID) (*TenantConfigValues, error)
}

// VehicleReader reads vehicle capacity and status (module 05).
type VehicleReader interface {
	GetVehicleCapacityAndStatus(ctx context.Context, tenantID, id uuid.UUID) (capacity int, status string, err error)
	GetVehicleCapacityCategoryAndStatus(ctx context.Context, tenantID, id uuid.UUID) (capacity int, category, status string, err error)
	GetVehicleCarrierID(ctx context.Context, tenantID, vehicleID uuid.UUID) (uuid.UUID, error)
}

// CarrierReader reads carrier status and motor constraints (module 03).
type CarrierReader interface {
	GetCarrierNameAndStatus(ctx context.Context, tenantID, carrierID uuid.UUID) (name, status string, err error)
}

// DriverReader reads driver status (module 06).
type DriverReader interface {
	GetDriverStatus(ctx context.Context, tenantID, id uuid.UUID) (status string, err error)
}

// TenantDestinationReader reads tenant factory destination for routes.
type TenantDestinationReader interface {
	GetDestination(ctx context.Context, tenantID uuid.UUID) (lat, lng float64, status string, err error)
	GetSlugAndStatus(ctx context.Context, tenantID uuid.UUID) (slug, status string, err error)
}

// PickupPointReader reads ordered pickup points for a route (module 07).
type PickupPointReader interface {
	ListActiveOrderedByRoute(ctx context.Context, tenantID, routeID uuid.UUID) ([]RoutePickupStop, error)
	CountPickupPointsByRoute(ctx context.Context, tenantID, routeID uuid.UUID) (int, error)
}

// PassengerReader counts active passengers for a route (module 07).
type PassengerReader interface {
	CountActivePassengersForRoute(ctx context.Context, tenantID, routeID uuid.UUID) (int, error)
	// CountActivePassengersForRoutes returns active passenger counts per route_id (missing keys → 0).
	CountActivePassengersForRoutes(ctx context.Context, tenantID uuid.UUID, routeIDs []uuid.UUID) (map[uuid.UUID]int, error)
	CountActivePassengersPerPickupPoint(ctx context.Context, tenantID, routeID uuid.UUID) (map[uuid.UUID]int, error)
}

// PickupSequenceReorderer delegates stop reordering to module 07 (ReorderPickupPointsUseCase).
type PickupSequenceReorderer interface {
	ReorderPickupPointsForRoute(ctx context.Context, tenantID, routeID uuid.UUID, orderedPickupPointIDs []uuid.UUID) error
}

// RoutingEngine computes route geometry from an ordered sequence of coordinates.
type RoutingEngine interface {
	Route(ctx context.Context, points []LatLng) (RouteGeometryResult, error)
}

// RouteExecutionReader reports whether a route has a non-terminal execution (module 09).
type RouteExecutionReader interface {
	HasInProgress(ctx context.Context, tenantID, routeID uuid.UUID) (bool, error)
}
