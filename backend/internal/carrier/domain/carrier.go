package domain

import (
	"time"

	"github.com/google/uuid"
)

// CarrierStatus is persisted in carriers.status (active | inactive).
type CarrierStatus string

const (
	CarrierStatusActive   CarrierStatus = "active"
	CarrierStatusInactive CarrierStatus = "inactive"
)

// Valid reports whether s is a known carrier status.
func (s CarrierStatus) Valid() bool {
	switch s {
	case CarrierStatusActive, CarrierStatusInactive:
		return true
	default:
		return false
	}
}

// Carrier is a tenant-scoped transport supplier (module 03).
type Carrier struct {
	ID                  uuid.UUID
	TenantID            uuid.UUID
	Name                string
	LegalName           string
	Document            string
	ContactName         string
	Phone               string
	Email               *string
	ContractedVehicles  int
	SeatsPerVehicle     int
	ContractRoutesCount int
	ContractClosedValue string
	Currency            string
	Notes               *string
	BaseAddress         string
	BaseLat             float64
	BaseLng             float64
	Status              CarrierStatus
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// CarrierFilter drives tenant-scoped listing.
type CarrierFilter struct {
	TenantID uuid.UUID
	Status   *CarrierStatus
	Search   string
	Page     int
	Limit    int
}
