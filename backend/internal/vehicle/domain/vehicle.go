package domain

import (
	"time"

	"github.com/google/uuid"
)

// VehicleStatus is the operational status of a fleet asset.
type VehicleStatus string

const (
	VehicleStatusActive      VehicleStatus = "active"
	VehicleStatusMaintenance VehicleStatus = "maintenance"
	VehicleStatusInactive    VehicleStatus = "inactive"
)

// Valid reports whether s is a known vehicle status.
func (s VehicleStatus) Valid() bool {
	switch s {
	case VehicleStatusActive, VehicleStatusMaintenance, VehicleStatusInactive:
		return true
	default:
		return false
	}
}

// Vehicle is a physical fleet asset.
type Vehicle struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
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

// VehicleStatusChange is an append-only history row (RN-05.11, RN-05.12).
type VehicleStatusChange struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	VehicleID  uuid.UUID
	FromStatus *VehicleStatus
	ToStatus   VehicleStatus
	ChangedAt  time.Time
	ChangedBy  *uuid.UUID
	Reason     *string
	Notes      *string
}

// FixedCostCategory enumerates recurring fixed cost kinds.
type FixedCostCategory string

const (
	FixedCostInsurance    FixedCostCategory = "insurance"
	FixedCostIPVA         FixedCostCategory = "ipva"
	FixedCostLeasing      FixedCostCategory = "leasing"
	FixedCostDepreciation FixedCostCategory = "depreciation"
	FixedCostOther        FixedCostCategory = "other"
)

// Valid returns true if c is a known category.
func (c FixedCostCategory) Valid() bool {
	switch c {
	case FixedCostInsurance, FixedCostIPVA, FixedCostLeasing, FixedCostDepreciation, FixedCostOther:
		return true
	default:
		return false
	}
}

// FixedCostPeriodicity is how amount is interpreted for consolidation.
type FixedCostPeriodicity string

const (
	FixedCostMonthly FixedCostPeriodicity = "monthly"
	FixedCostYearly  FixedCostPeriodicity = "yearly"
)

// Valid returns true if p is monthly or yearly.
func (p FixedCostPeriodicity) Valid() bool {
	switch p {
	case FixedCostMonthly, FixedCostYearly:
		return true
	default:
		return false
	}
}

// VehicleFixedCost is a recurring cost attached to a vehicle.
type VehicleFixedCost struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	VehicleID      uuid.UUID
	Category       FixedCostCategory
	Description    *string
	Amount         string // decimal string from DB
	Periodicity    FixedCostPeriodicity
	EffectiveFrom  time.Time
	EffectiveUntil *time.Time
	CreatedBy      uuid.UUID
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// VehicleFilter drives tenant-scoped vehicle listing.
type VehicleFilter struct {
	TenantID uuid.UUID
	Status   *VehicleStatus
	Search   string // plate, internal_code, model (ILIKE)
	Page     int
	Limit    int
}

// HistoryFilter paginates status history for a vehicle.
type HistoryFilter struct {
	TenantID  uuid.UUID
	VehicleID uuid.UUID
	From      *time.Time
	To        *time.Time
	Page      int
	Limit     int
}
