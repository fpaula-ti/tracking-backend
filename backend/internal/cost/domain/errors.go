package domain

import "errors"

var (
	// ErrNoActiveJourney is returned when the driver has no active journey for fuel logging.
	ErrNoActiveJourney = errors.New("no active journey")
	// ErrNoOperationalVehicle is returned when no vehicle can be resolved from journey/executions.
	ErrNoOperationalVehicle = errors.New("no operational vehicle resolved")
	// ErrCostEventNotFound is returned when a referenced event does not exist in the tenant.
	ErrCostEventNotFound = errors.New("cost event not found")
	// ErrFuelAlertNotFound is returned when a fuel efficiency alert does not exist.
	ErrFuelAlertNotFound = errors.New("fuel alert not found")
)
