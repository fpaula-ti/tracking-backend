package domain

import "fmt"

// ValidationError is returned for field-level input validation failures.
type ValidationError struct {
	Field   string
	Rule    string
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

// VehicleNotFoundError is returned when a vehicle does not exist for the tenant.
type VehicleNotFoundError struct{}

func (e *VehicleNotFoundError) Error() string { return "vehicle not found" }

// DuplicateLicensePlateError is returned when license plate already exists for the tenant (RN-05.5).
type DuplicateLicensePlateError struct {
	Plate string
}

func (e *DuplicateLicensePlateError) Error() string {
	return fmt.Sprintf("duplicate license plate: %s", e.Plate)
}

// FixedCostNotFoundError is returned when a fixed cost row is missing.
type FixedCostNotFoundError struct{}

func (e *FixedCostNotFoundError) Error() string { return "fixed cost not found" }

// InvalidStatusTransitionError is returned when a status transition is not allowed.
type InvalidStatusTransitionError struct {
	From VehicleStatus
	To   VehicleStatus
}

func (e *InvalidStatusTransitionError) Error() string {
	return fmt.Sprintf("invalid status transition from %s to %s", e.From, e.To)
}

// FixedCostAlreadyTerminatedError is returned when terminating an already closed cost.
type FixedCostAlreadyTerminatedError struct{}

func (e *FixedCostAlreadyTerminatedError) Error() string {
	return "fixed cost already terminated"
}

// FixedCostImmutableError is returned when mutating a terminated fixed cost.
type FixedCostImmutableError struct{}

func (e *FixedCostImmutableError) Error() string {
	return "fixed cost is terminated and cannot be updated"
}
