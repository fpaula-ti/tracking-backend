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
	HardDeleteProposalRoute(ctx context.Context, tenantID, routeID uuid.UUID) error
	GetLatestRouteVehicleDriverDeadline(ctx context.Context, tenantID uuid.UUID) (vehicleID, driverID uuid.UUID, arrivalDeadline string, err error)
}

// RouteGenerationStore persists motor executions and route links (module 08).
type RouteGenerationStore interface {
	InsertExecution(ctx context.Context, e *RouteGenerationExecution) error
	InsertLink(ctx context.Context, tenantID, executionID, routeID uuid.UUID) error
	ListExecutions(ctx context.Context, tenantID uuid.UUID, status *RouteGenerationExecutionStatus, page, limit int) ([]RouteGenerationExecution, int, error)
	GetExecution(ctx context.Context, tenantID, executionID uuid.UUID) (*RouteGenerationExecution, error)
	ListLinksByExecution(ctx context.Context, tenantID, executionID uuid.UUID) ([]RouteGenerationRouteLink, error)
	UpdateLinkStatus(ctx context.Context, tenantID, executionID, routeID uuid.UUID, status RouteGenerationLinkStatus) error
	SetExecutionStatus(ctx context.Context, tenantID, executionID uuid.UUID, status RouteGenerationExecutionStatus) error
	CountPendingLinks(ctx context.Context, tenantID, executionID uuid.UUID) (int, error)
	PendingExecutionForRoute(ctx context.Context, tenantID, routeID uuid.UUID) (uuid.UUID, error)
}

// RouteGenerationEngine builds proposed route payloads for persistence (stub or real solver).
type RouteGenerationEngine interface {
	BuildProposals(ctx context.Context, in RouteGenerationEngineInput) ([]ProposedRoute, error)
}

// RouteGenerationEngineInput is resolved by the application before calling the engine.
type RouteGenerationEngineInput struct {
	Mode            GenerateMode
	TenantID        uuid.UUID
	VehicleID       uuid.UUID
	DriverID        uuid.UUID
	ArrivalDeadline string
	FactoryLat      float64
	FactoryLng      float64
	Passengers      []MotorPassenger
	Contract        MotorContractInfo
	ExistingRoutes  []MotorExistingRoute
}

// MotorPassenger is a selected bag passenger eligible for the motor.
type MotorPassenger struct {
	ID  uuid.UUID
	Lat float64
	Lng float64
}

// MotorContractInfo carries M03 closed-contract constraints.
type MotorContractInfo struct {
	Modality                 string
	ContractedRouteCount     int
	AllowedVehicleCategories []string
	ExistingRouteCount       int
	VehicleCapacity          int
	VehicleCategory          string
}

// MotorExistingRoute is an active route slot for redistribute mode.
type MotorExistingRoute struct {
	RouteID         uuid.UUID
	VehicleID       uuid.UUID
	Capacity        int
	Occupied        int
	VehicleCategory string
}

// ProposedPickupStop is one pickup sequence on a proposed route.
type ProposedPickupStop struct {
	Seq          int
	Lat          float64
	Lng          float64
	PassengerIDs []uuid.UUID
}

// ProposedRoute is one generated route proposal (persisted as routes + pickup + passenger moves).
type ProposedRoute struct {
	Name            string
	VehicleID       uuid.UUID
	DriverID        uuid.UUID
	ArrivalDeadline string
	PickupStops     []ProposedPickupStop
	FactoryLat      float64
	FactoryLng      float64
	// ExistingRouteID set in redistribute mode (assign to existing route).
	ExistingRouteID *uuid.UUID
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
	GetCarrierContractRoutesCount(ctx context.Context, tenantID, carrierID uuid.UUID) (int, error)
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
	CountActiveBagPassengersByTenant(ctx context.Context, tenantID uuid.UUID) (int, error)
	ListActiveBagPassengerIDsByTenant(ctx context.Context, tenantID uuid.UUID) ([]uuid.UUID, error)
	ListMotorEligiblePassengers(ctx context.Context, tenantID uuid.UUID, passengerIDs []uuid.UUID) ([]MotorPassenger, error)
}

// ContractMotorReader reads motor constraints for a carrier (module 03).
type ContractMotorReader interface {
	GetCarrierMotorInfo(ctx context.Context, tenantID, carrierID uuid.UUID) (*MotorContractInfo, error)
}

// RouteMotorReader lists carrier routes for redistribute mode.
type RouteMotorReader interface {
	CountActiveRoutesByCarrier(ctx context.Context, tenantID, carrierID uuid.UUID) (int, error)
	ListRedistributeSlots(ctx context.Context, tenantID, carrierID uuid.UUID) ([]MotorExistingRoute, error)
}

// ProposalPassengerBinder assigns bag passengers to a pickup point inside a transaction (module 08 MVP).
type ProposalPassengerBinder interface {
	CreatePickupAndAssignBagPassengers(ctx context.Context, tenantID, routeID uuid.UUID, seq int, lat, lng float64, passengerIDs []uuid.UUID) (pickupID uuid.UUID, err error)
	CreateFactoryStop(ctx context.Context, tenantID, routeID uuid.UUID, seq int, lat, lng float64) error
	AssignPassengersToRoute(ctx context.Context, tenantID, routeID uuid.UUID, groups []ProposedPickupStop) error
	UnassignPassengersForRoute(ctx context.Context, tenantID, routeID uuid.UUID) error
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
