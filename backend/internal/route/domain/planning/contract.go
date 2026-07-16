package planning

import "github.com/FlavioVilaca/tracking/internal/route/domain"

// ValidateCreateMode checks whether create mode is allowed under contract rules.
func ValidateCreateMode(c ContractConstraints) error {
	if !c.ClosedContract {
		return nil
	}
	if c.ContractedRouteCount <= 0 {
		return nil
	}
	if c.ExistingRouteCount >= c.ContractedRouteCount {
		return &domain.CreateDisabledContractFullError{}
	}
	return nil
}

// RoutesToCreate returns how many new routes create mode should produce.
func RoutesToCreate(c ContractConstraints, passengerCount, vehicleCapacity int) int {
	if vehicleCapacity < 1 {
		vehicleCapacity = passengerCount
	}
	if c.ClosedContract && c.ContractedRouteCount > 0 {
		remaining := c.ContractedRouteCount - c.ExistingRouteCount
		if remaining <= 0 {
			return 0
		}
		needed := (passengerCount + vehicleCapacity - 1) / vehicleCapacity
		if needed > remaining {
			return remaining
		}
		if c.ExistingRouteCount == 0 {
			return c.ContractedRouteCount
		}
		return needed
	}
	if passengerCount == 0 {
		return 0
	}
	return (passengerCount + vehicleCapacity - 1) / vehicleCapacity
}

// VehicleCategoryAllowed reports whether category is permitted (empty allow-list = any).
func VehicleCategoryAllowed(allowed []string, category string) bool {
	if len(allowed) == 0 {
		return true
	}
	if category == "" {
		return false
	}
	for _, a := range allowed {
		if a == category {
			return true
		}
	}
	return false
}
