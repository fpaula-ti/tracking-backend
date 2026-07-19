package domain

import (
	"context"

	"github.com/google/uuid"
)

// Repository defines persistence for carriers.
type Repository interface {
	Create(ctx context.Context, c *Carrier) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Carrier, error)
	List(ctx context.Context, filter CarrierFilter) ([]Carrier, int, error)
	Update(ctx context.Context, c *Carrier) error
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status CarrierStatus) error
}
