package domain

// GenerateMode is the automatic motor operation (RN-08.35).
type GenerateMode string

const (
	GenerateModeCreate       GenerateMode = "create"
	GenerateModeRedistribute GenerateMode = "redistribute"
)

func (m GenerateMode) Valid() bool {
	return m == GenerateModeCreate || m == GenerateModeRedistribute
}

// NoPassengersSelectedError when passenger_ids is empty.
type NoPassengersSelectedError struct{}

func (e *NoPassengersSelectedError) Error() string { return "no passengers selected" }

// NoGeocodedPassengersError when none of the selected passengers have geocode.
type NoGeocodedPassengersError struct{}

func (e *NoGeocodedPassengersError) Error() string { return "no geocoded passengers among selection" }

// RoutingUnavailableError is RN-08.24 when OSRM fails in the automatic motor.
type RoutingUnavailableError struct {
	Cause error
}

func (e *RoutingUnavailableError) Error() string {
	if e.Cause != nil {
		return "routing unavailable: " + e.Cause.Error()
	}
	return "routing unavailable"
}

// CreateDisabledContractFullError is RN-08.30 when closed contract already has N routes.
type CreateDisabledContractFullError struct{}

func (e *CreateDisabledContractFullError) Error() string {
	return "create disabled: contracted route count reached"
}

// RedistributeNoRoutesError when client has no routes for redistribute mode.
type RedistributeNoRoutesError struct{}

func (e *RedistributeNoRoutesError) Error() string { return "no existing routes to redistribute into" }

// CapacityExceededClosedContractError when redistribute cannot fit all passengers.
type CapacityExceededClosedContractError struct {
	Requested int
	Available int
}

func (e *CapacityExceededClosedContractError) Error() string {
	return "insufficient capacity on existing routes for closed contract"
}

// VehicleTypeNotAllowedError is RN-08.33.
type VehicleTypeNotAllowedError struct {
	Category string
}

func (e *VehicleTypeNotAllowedError) Error() string {
	return "vehicle category not allowed by contract"
}
