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

// CarrierNotFoundError is returned when carrier_id does not belong to the tenant (RN-05.4).
type CarrierNotFoundError struct{}

func (e *CarrierNotFoundError) Error() string { return "carrier not found" }

// DuplicateLicensePlateError is returned when license plate already exists for the tenant (RN-05.3).
type DuplicateLicensePlateError struct {
	Plate string
}

func (e *DuplicateLicensePlateError) Error() string {
	return fmt.Sprintf("duplicate license plate: %s", e.Plate)
}
