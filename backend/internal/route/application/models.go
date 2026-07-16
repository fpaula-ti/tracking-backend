package application

import "github.com/FlavioVilaca/tracking/internal/route/domain"

// RouteDetail augments a persisted route with cross-context read models (GET /routes/:id).
type RouteDetail struct {
	Route                    domain.Route
	VehiclePassengerCapacity int
	ActivePassengerCount     int
	PickupPointCount         int
	CapacityRemaining        int
	CapacityOK               bool
	DurationOK               bool
	// IsOperable is true when the route may start operational work (RN-08.13).
	IsOperable bool
	// HasActiveContract mirrors UI expectation: operational_status != inactive (RN-03.7 compat).
	HasActiveContract bool
	Warnings          []string
	// AffectedPassengersCount is set after archive (RN-08.9); otherwise zero.
	AffectedPassengersCount int
	// RoutingEngine is set only after POST calculate-geometry (gate D2); not persisted.
	RoutingEngine *string
}
