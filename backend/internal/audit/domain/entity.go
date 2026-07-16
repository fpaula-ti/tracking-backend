package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Event is an append-only audit event (producer input).
type Event struct {
	TenantID      *uuid.UUID
	ActorUserID   uuid.UUID
	ActorRole     string
	Action        string
	EntityType    string
	EntityID      *uuid.UUID
	DiffJSON      json.RawMessage
	CorrelationID string
	IPUA          string
	TraceID       string
}

// AuditLog is a persisted row (read model).
type AuditLog struct {
	ID            uuid.UUID
	TS            time.Time
	TenantID      *uuid.UUID
	ActorUserID   uuid.UUID
	ActorRole     string
	Action        string
	EntityType    string
	EntityID      *uuid.UUID
	DiffJSON      json.RawMessage
	CorrelationID *string
	IPUA          *string
	TraceID       *string
}

// ListFilter scopes and filters list queries (RN-20.2, RN-20.5).
type ListFilter struct {
	// ScopeTenantID forces tenant_id = ScopeTenantID (tenant JWT users).
	ScopeTenantID *uuid.UUID
	// FilterTenantID optional extra filter for platform users (query param).
	FilterTenantID *uuid.UUID
	EntityType     *string
	Action         *string
	ActorUserID    *uuid.UUID
	FromTS         *time.Time
	ToTS           *time.Time
}
