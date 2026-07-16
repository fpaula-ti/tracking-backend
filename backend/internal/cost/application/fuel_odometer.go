package application

// ODOMETER_REGRESSION is returned when fuel odometer_km is below the last fuel record (RN-12.1).
const ODOMETER_REGRESSION = "ODOMETER_REGRESSION"

func validateFuelOdometerNotRegression(last *float64, current float64) error {
	if last == nil {
		return nil
	}
	if current < *last {
		return &BusinessRuleViolation{
			Code:    ODOMETER_REGRESSION,
			Message: "odometer_km must be greater than or equal to the last fuel supply for this vehicle",
		}
	}
	return nil
}
