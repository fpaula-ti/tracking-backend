package domain

import "fmt"

// ValidationError is returned for invalid input.
type ValidationError struct {
	Field   string
	Rule    string
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

// PassengerNotFoundError when passenger missing for tenant.
type PassengerNotFoundError struct{}

func (e *PassengerNotFoundError) Error() string { return "passenger not found" }

// PickupPointNotFoundError when pickup point missing for tenant/route.
type PickupPointNotFoundError struct{}

func (e *PickupPointNotFoundError) Error() string { return "pickup point not found" }

// ClientMismatchError is RN-07.2.
type ClientMismatchError struct{}

func (e *ClientMismatchError) Error() string {
	return "passenger client_id does not match route client"
}

// CapacityExceededError is RN-07.11.
type CapacityExceededError struct {
	Capacity   int
	Passengers int
}

func (e *CapacityExceededError) Error() string {
	return fmt.Sprintf("capacity exceeded: %d active passengers > %d capacity", e.Passengers, e.Capacity)
}

// PickupTooCloseError is RN-07.6.
type PickupTooCloseError struct {
	DistanceM float64
	MinimumM  int
}

func (e *PickupTooCloseError) Error() string {
	return fmt.Sprintf("pickup too close: %.1f m < %d m minimum", e.DistanceM, e.MinimumM)
}

// PickupOutsideRouteAreaError when coordinates are too far from the route operational area.
type PickupOutsideRouteAreaError struct {
	DistanceM float64
	MaximumM  float64
}

func (e *PickupOutsideRouteAreaError) Error() string {
	return fmt.Sprintf("pickup outside route area: %.0f m > %.0f m maximum from route anchors", e.DistanceM, e.MaximumM)
}

// PickupPointNoRoadInRadiusError is RN-07.12 when OSRM cannot snap within tenant radius.
type PickupPointNoRoadInRadiusError struct {
	DistanceM float64
	MaximumM  float64
}

func (e *PickupPointNoRoadInRadiusError) Error() string {
	return fmt.Sprintf("no road within %.0f m (nearest %.0f m)", e.MaximumM, e.DistanceM)
}

// RoadSnapUnavailableError when the routing engine cannot be reached.
type RoadSnapUnavailableError struct {
	Cause error
}

func (e *RoadSnapUnavailableError) Error() string {
	return "road snap unavailable"
}

func (e *RoadSnapUnavailableError) Unwrap() error { return e.Cause }

// AddressNotFoundError when geocoder returns no results.
type AddressNotFoundError struct {
	Query string
}

func (e *AddressNotFoundError) Error() string {
	return "address not found"
}

// GeocodeUnavailableError when geocoder cannot be reached or is not configured.
type GeocodeUnavailableError struct {
	Cause error
}

func (e *GeocodeUnavailableError) Error() string {
	return "geocode unavailable"
}

func (e *GeocodeUnavailableError) Unwrap() error { return e.Cause }

// MaxPickupReferenceNameLen is the product limit for pickup point display names.
const MaxPickupReferenceNameLen = 25

// PickupHasActivePassengersError is RN-07.10.
type PickupHasActivePassengersError struct{}

func (e *PickupHasActivePassengersError) Error() string {
	return "pickup point has active passengers"
}

// PickupHasLinkedPassengersError when DELETE pickup would orphan passenger rows.
type PickupHasLinkedPassengersError struct{}

func (e *PickupHasLinkedPassengersError) Error() string {
	return "pickup point still has linked passengers"
}

// CrossTenantReferenceError when FK targets another tenant.
type CrossTenantReferenceError struct {
	Field string
}

func (e *CrossTenantReferenceError) Error() string {
	return fmt.Sprintf("cross-tenant reference: %s", e.Field)
}

// DuplicatePassengerDocumentError for UNIQUE (tenant_id, document).
type DuplicatePassengerDocumentError struct{}

func (e *DuplicatePassengerDocumentError) Error() string {
	return "duplicate passenger document for tenant"
}

// RouteNotFoundError when route missing for tenant.
type RouteNotFoundError struct{}

func (e *RouteNotFoundError) Error() string { return "route not found" }

// PassengerImportCannotCommitError when import preview has blocking rows or capacity violation.
type PassengerImportCannotCommitError struct{}

func (e *PassengerImportCannotCommitError) Error() string {
	return "passenger import cannot be committed: fix preview errors and retry"
}
