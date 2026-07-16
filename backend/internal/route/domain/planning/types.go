package planning

import "github.com/google/uuid"

// PassengerPoint is an eligible bag passenger with coordinates.
type PassengerPoint struct {
	ID  uuid.UUID
	Lat float64
	Lng float64
}

// ExistingRouteSlot is a route that can receive passengers in redistribute mode.
type ExistingRouteSlot struct {
	RouteID       uuid.UUID
	VehicleID     uuid.UUID
	Capacity      int
	Occupied      int
	VehicleCategory string
}

// RemainingCapacity returns free seats on the route.
func (s ExistingRouteSlot) RemainingCapacity() int {
	r := s.Capacity - s.Occupied
	if r < 0 {
		return 0
	}
	return r
}

// ContractConstraints holds closed-contract motor rules from M03.
type ContractConstraints struct {
	ClosedContract          bool
	ContractedRouteCount    int
	AllowedVehicleCategories []string
	ExistingRouteCount      int
}

// PickupGroup is passengers sharing one pickup stop (same coordinates cluster).
type PickupGroup struct {
	Lat          float64
	Lng          float64
	PassengerIDs []uuid.UUID
}

// RouteAllocation is one proposed route output from planning.
type RouteAllocation struct {
	Name         string
	VehicleID    uuid.UUID
	DriverID     uuid.UUID
	PickupGroups []PickupGroup
	FactoryLat   float64
	FactoryLng   float64
}

// RedistributeAssignment places passengers on an existing route.
type RedistributeAssignment struct {
	RouteID       uuid.UUID
	PassengerIDs  []uuid.UUID
	NewPickupGroups []PickupGroup
}
