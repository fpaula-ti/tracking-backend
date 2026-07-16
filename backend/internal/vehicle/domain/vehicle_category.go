package domain

// ValidVehicleCategory reports allowed categories for the route motor (RN-08.33).
func ValidVehicleCategory(category string) bool {
	switch category {
	case "van", "micro_onibus", "onibus", "car":
		return true
	default:
		return false
	}
}
