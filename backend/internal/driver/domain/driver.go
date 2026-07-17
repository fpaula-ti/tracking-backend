package domain

import (
	"time"

	"github.com/google/uuid"
)

// DriverStatus is persisted in drivers.status (active | inactive).
type DriverStatus string

const (
	DriverStatusActive   DriverStatus = "active"
	DriverStatusInactive DriverStatus = "inactive"
)

func (s DriverStatus) Valid() bool {
	switch s {
	case DriverStatusActive, DriverStatusInactive:
		return true
	default:
		return false
	}
}

// Driver is the tenant-scoped driver profile (module 06).
// BaseLat/BaseLng are read from DB for journey use only; not exposed via driver API.
type Driver struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	UserID    uuid.UUID
	Name      string
	Document  string
	Email     string
	Phone     string
	BaseLat   *float64
	BaseLng   *float64
	Status    DriverStatus
	CreatedAt time.Time
	UpdatedAt time.Time
}

// DriverFilter drives tenant-scoped listing.
type DriverFilter struct {
	TenantID uuid.UUID
	Status   *DriverStatus
	Search   string
	Page     int
	Limit    int
}
