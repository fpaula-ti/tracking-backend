package domain

import "time"

// ValidatePeriod ensures period_end is not before period_start (RN-19 / shared with M13).
func ValidatePeriod(from, to time.Time) error {
	if to.Before(from) {
		return ErrInvalidPeriod
	}
	return nil
}
