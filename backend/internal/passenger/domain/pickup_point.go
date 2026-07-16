package domain

import (
	"time"

	"github.com/google/uuid"
)

// PickupPoint is a passenger boarding stop on a route (module 07).
// Exists only while ≥1 active passenger references it (RN-07.21).
type PickupPoint struct {
	ID                 uuid.UUID
	TenantID           uuid.UUID
	RouteID            uuid.UUID
	SequenceOrder      int
	ReferenceName      string
	AddressDescription *string
	Lat                float64
	Lng                float64
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// SequenceOrderUpdate is used for bulk reorder (RN-07 reorder algorithm).
type SequenceOrderUpdate struct {
	ID            uuid.UUID
	SequenceOrder int
	TenantID      uuid.UUID
	RouteID       uuid.UUID
}
