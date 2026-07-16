package domain

import "time"

// CNHExpiringWindowDays is the number of days before expiry to flag a driver as expiring.
const CNHExpiringWindowDays = 30

// CNHStatus classifies driver license validity relative to a reference date.
type CNHStatus string

const (
	CNHStatusValid    CNHStatus = "valid"
	CNHStatusExpiring CNHStatus = "expiring"
	CNHStatusExpired  CNHStatus = "expired"
)

// CNHAlertFilter narrows driver listing by CNH alert state.
type CNHAlertFilter string

const (
	CNHAlertExpired  CNHAlertFilter = "expired"
	CNHAlertExpiring CNHAlertFilter = "expiring"
)

func (f CNHAlertFilter) Valid() bool {
	switch f {
	case CNHAlertExpired, CNHAlertExpiring:
		return true
	default:
		return false
	}
}

// ResolveCNHStatus returns the CNH status for a given expiry date and reference day (UTC date only).
func ResolveCNHStatus(expiry *time.Time, today time.Time) CNHStatus {
	if expiry == nil {
		return CNHStatusValid
	}
	todayDay := truncateToUTCDate(today)
	expDay := truncateToUTCDate(*expiry)
	if expDay.Before(todayDay) {
		return CNHStatusExpired
	}
	expiringUntil := todayDay.AddDate(0, 0, CNHExpiringWindowDays)
	if !expDay.After(expiringUntil) {
		return CNHStatusExpiring
	}
	return CNHStatusValid
}

// DaysUntilCNHExpiry returns whole days until expiry (negative if already expired). Nil expiry returns nil.
func DaysUntilCNHExpiry(expiry *time.Time, today time.Time) *int {
	if expiry == nil {
		return nil
	}
	todayDay := truncateToUTCDate(today)
	expDay := truncateToUTCDate(*expiry)
	days := int(expDay.Sub(todayDay).Hours() / 24)
	return &days
}

func truncateToUTCDate(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
