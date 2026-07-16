package domain

// ValidateStatusTransition enforces the state machine from module 05 skill §4.
func ValidateStatusTransition(from, to VehicleStatus) error {
	if from == to {
		return nil
	}
	switch from {
	case VehicleStatusActive:
		if to == VehicleStatusMaintenance || to == VehicleStatusInactive {
			return nil
		}
	case VehicleStatusMaintenance:
		if to == VehicleStatusActive || to == VehicleStatusInactive {
			return nil
		}
	case VehicleStatusInactive:
		if to == VehicleStatusActive {
			return nil
		}
	}
	return &InvalidStatusTransitionError{From: from, To: to}
}
