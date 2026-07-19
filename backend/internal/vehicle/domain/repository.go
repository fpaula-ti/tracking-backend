package domain

import (
	"context"

	"github.com/google/uuid"
)

// Repository defines persistence for vehicles.
type Repository interface {
	Create(ctx context.Context, v *Vehicle) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Vehicle, error)
	List(ctx context.Context, filter VehicleFilter) ([]Vehicle, int, error)
	Update(ctx context.Context, v *Vehicle) error
	UpdateStatus(ctx context.Context, tenantID, vehicleID uuid.UUID, newStatus VehicleStatus) error
	CountActivePlannedRoutes(ctx context.Context, tenantID, vehicleID uuid.UUID) (int, error)
	GetCarrierInTenant(ctx context.Context, tenantID, carrierID uuid.UUID) (status string, err error)
}
