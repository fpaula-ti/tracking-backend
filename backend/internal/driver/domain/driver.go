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
type Driver struct {
	ID                  uuid.UUID
	TenantID            uuid.UUID
	UserID              uuid.UUID
	Name                string
	Document            *string
	CNHNumber           *string
	CNHExpiry           *time.Time
	Email               *string
	Phone               *string
	AddressStreet       *string
	AddressNumber       *string
	AddressNeighborhood *string
	AddressCity         *string
	AddressState        *string
	BaseLat             *float64
	BaseLng             *float64
	Status              DriverStatus
	Notes               *string
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// DriverFilter drives tenant-scoped listing.
type DriverFilter struct {
	TenantID  uuid.UUID
	Status    *DriverStatus
	CNHAlert  *CNHAlertFilter
	Search    string
	Page      int
	Limit     int
}
