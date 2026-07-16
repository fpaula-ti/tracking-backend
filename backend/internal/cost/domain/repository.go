package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// ListFilter filters cost events for a tenant.
type ListFilter struct {
	VehicleID  *uuid.UUID
	EventType  *EventType
	From       *time.Time
	To         *time.Time
	Page       int
	PerPage    int
}

// Repository persists operational cost events (INSERT only).
type Repository interface {
	InsertOrGet(ctx context.Context, e CostEvent) (CostEvent, bool, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (CostEvent, error)
	GetLastFuelOdometerKm(ctx context.Context, tenantID, vehicleID uuid.UUID) (*float64, error)
	List(ctx context.Context, tenantID uuid.UUID, f ListFilter) ([]CostEvent, int64, error)
}
