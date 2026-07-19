package domain

import (
	"time"

	"github.com/google/uuid"
)

// VehicleStatus is the cadastral status of a fleet asset (RN-05.8).
type VehicleStatus string

const (
	VehicleStatusActive   VehicleStatus = "active"
	VehicleStatusInactive VehicleStatus = "inactive"
)

// Valid reports whether s is a known vehicle status.
func (s VehicleStatus) Valid() bool {
	switch s {
	case VehicleStatusActive, VehicleStatusInactive:
		return true
	default:
		return false
	}
}

// Vehicle is a physical fleet asset.
type Vehicle struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	CarrierID         uuid.UUID
	LicensePlate      string
	InternalCode      *string
	Brand             *string
	Model             *string
	ManufactureYear   *int
	PassengerCapacity int
	VehicleCategory   *string // van | micro_onibus | onibus | car (motor RN-08.33)
	Status            VehicleStatus
	Notes             *string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// VehicleFilter drives tenant-scoped vehicle listing.
type VehicleFilter struct {
	TenantID uuid.UUID
	Status   *VehicleStatus
	Search   string // plate, internal_code, model (ILIKE)
	Page     int
	Limit    int
}
