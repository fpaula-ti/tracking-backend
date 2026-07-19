package domain

import "fmt"

// ValidationError is returned for field-level input validation failures.
type ValidationError struct {
	Field   string
	Rule    string
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

// RouteNotFoundError is returned when a route does not exist for the tenant.
type RouteNotFoundError struct{}

func (e *RouteNotFoundError) Error() string { return "route not found" }

// VehicleUnavailableError is RN-05.2 when assigning vehicle to route.
type VehicleUnavailableError struct{}

func (e *VehicleUnavailableError) Error() string { return "vehicle unavailable for route assignment" }

// DriverInactiveError is RN-06.1 when assigning driver to route.
type DriverInactiveError struct{}

func (e *DriverInactiveError) Error() string { return "driver inactive for route assignment" }

// TenantSuspendedError is RN-03.3 when using client as destination.
type TenantSuspendedError struct{}

func (e *TenantSuspendedError) Error() string { return "tenant suspended for route destination" }

// CarrierNotFoundError when carrier_id does not belong to the tenant (RN-08.11).
type CarrierNotFoundError struct{}

func (e *CarrierNotFoundError) Error() string { return "carrier not found" }

// CarrierInactiveError when carrier is not active.
type CarrierInactiveError struct{}

func (e *CarrierInactiveError) Error() string { return "carrier inactive for route assignment" }

// VehicleCarrierMismatchError is RN-08.11 when vehicle.carrier_id != route.carrier_id.
type VehicleCarrierMismatchError struct{}

func (e *VehicleCarrierMismatchError) Error() string {
	return "vehicle does not belong to route carrier"
}

// CrossTenantReferenceError when FK targets belong to another tenant.
type CrossTenantReferenceError struct {
	Field string
}

func (e *CrossTenantReferenceError) Error() string {
	return fmt.Sprintf("cross-tenant reference: %s", e.Field)
}

// CapacityExceededError is RN-08.1 at publish time.
type CapacityExceededError struct {
	Capacity   int
	Passengers int
}

func (e *CapacityExceededError) Error() string {
	return fmt.Sprintf("capacity exceeded: %d passengers > %d capacity", e.Passengers, e.Capacity)
}

// DurationExceedsLimitError is RN-08.3 without approved override.
type DurationExceedsLimitError struct {
	Max       int
	Estimated int
}

func (e *DurationExceedsLimitError) Error() string {
	return fmt.Sprintf("duration exceeds limit: estimated %d min > max %d min", e.Estimated, e.Max)
}

// NoGeometryError when publish requires calculated geometry.
type NoGeometryError struct{}

func (e *NoGeometryError) Error() string { return "geometry not calculated" }

// DurationOverrideNotNeededError when approving override but duration is within limit.
type DurationOverrideNotNeededError struct{}

func (e *DurationOverrideNotNeededError) Error() string { return "duration override not needed" }

// RouteImmutableError when PUT/PATCH conflicts with status (e.g. archived).
type RouteImmutableError struct {
	Reason string
}

func (e *RouteImmutableError) Error() string { return e.Reason }

// DuplicateRouteCodeError for unique (tenant_id, code).
type DuplicateRouteCodeError struct{}

func (e *DuplicateRouteCodeError) Error() string { return "duplicate route code for tenant" }

// RouteCodeRequiredError when operator code is missing or blank (RN-08.11).
type RouteCodeRequiredError struct{}

func (e *RouteCodeRequiredError) Error() string { return "route code is required" }

// InternalCodeImmutableError when a client tries to change internal_code (RN-08.10).
type InternalCodeImmutableError struct{}

func (e *InternalCodeImmutableError) Error() string { return "internal_code is immutable" }

// OperationalStatusReadonlyError when HTTP body tries to set operational_status (RN-08.12).
type OperationalStatusReadonlyError struct{}

func (e *OperationalStatusReadonlyError) Error() string {
	return "operational_status cannot be changed via this API"
}

// InvalidOperationalTransitionError when a disallowed operational_status jump is requested.
type InvalidOperationalTransitionError struct {
	From OperationalStatus
	To   OperationalStatus
}

func (e *InvalidOperationalTransitionError) Error() string {
	return "invalid operational_status transition"
}

// PickupPointsUnavailableError when pickup_points table is missing (migração 07 ainda não aplicada).
type PickupPointsUnavailableError struct{}

func (e *PickupPointsUnavailableError) Error() string { return "pickup_points not available" }

// RoutingEngineUnavailableError is returned when OSRM/Valhalla fails (HTTP 503).
type RoutingEngineUnavailableError struct {
	Cause error
}

func (e *RoutingEngineUnavailableError) Error() string {
	if e.Cause != nil {
		return "routing engine unavailable: " + e.Cause.Error()
	}
	return "routing engine unavailable"
}

// ActiveExecutionsBlockArchiveError when archiving while executions are not terminal (RN-08.9).
type ActiveExecutionsBlockArchiveError struct{}

func (e *ActiveExecutionsBlockArchiveError) Error() string {
	return "cannot archive route with active route executions"
}

// StatusTransitionNotAllowedError for unsupported PATCH status changes.
type StatusTransitionNotAllowedError struct {
	Message string
}

func (e *StatusTransitionNotAllowedError) Error() string { return e.Message }

// NoActivePickupPointsError when geometry or publish requires at least one active pickup point.
type NoActivePickupPointsError struct{}

func (e *NoActivePickupPointsError) Error() string {
	return "at least one active pickup point is required"
}

// RouteNotOperableError is returned when a route execution must not start (HTTP 422 ROUTE_NOT_OPERABLE).
type RouteNotOperableError struct {
	Reason string
}

func (e *RouteNotOperableError) Error() string {
	if e.Reason != "" {
		return "route not operable: " + e.Reason
	}
	return "route not operable"
}

// BagEmptyError when automatic generation requires at least one bag passenger (RN-08.20).
type BagEmptyError struct{}

func (e *BagEmptyError) Error() string { return "no active passengers in bag for this client" }

// NoTemplateRouteError when tenant has no prior route for client to copy vehicle/driver/deadline from.
type NoTemplateRouteError struct{}

func (e *NoTemplateRouteError) Error() string {
	return "create at least one manual route for this client before using automatic generation"
}

// RouteGenerationExecutionNotFoundError is returned when execution id is unknown for tenant.
type RouteGenerationExecutionNotFoundError struct{}

func (e *RouteGenerationExecutionNotFoundError) Error() string {
	return "route generation execution not found"
}

// RouteProposalStateError when approve/reject is not applicable to current route state.
type RouteProposalStateError struct{}

func (e *RouteProposalStateError) Error() string { return "route is not in a pending proposal state" }
