package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// CostEvent is an append-only ledger row (RN-12.4).
type CostEvent struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	VehicleID         uuid.UUID
	EventType         EventType
	OccurredAt        time.Time
	Amount            string // decimal text
	Currency          string
	Source            string // web | app_driver | import
	CreatedBy         uuid.UUID
	CreatedAt         time.Time
	RefersToEventID   *uuid.UUID
	Reason            *string
	Payload           json.RawMessage
	ClientEventID     uuid.UUID
}
