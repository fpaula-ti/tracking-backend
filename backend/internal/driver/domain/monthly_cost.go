package domain

import (
	"time"

	"github.com/google/uuid"
)

// DriverMonthlyCost is one row in the immutable monthly cost ledger (RN-06.8).
type DriverMonthlyCost struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	DriverID       uuid.UUID
	YearMonth      string
	Amount         string
	Notes          *string
	CreatedBy      uuid.UUID
	CreatedAt      time.Time
	SupersededByID *uuid.UUID
}
