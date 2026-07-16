package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Repository defines persistence for vehicles, status history, and fixed costs.
type Repository interface {
	CreateWithBootstrapHistory(ctx context.Context, v *Vehicle, changedBy uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Vehicle, error)
	List(ctx context.Context, filter VehicleFilter) ([]Vehicle, int, error)
	Update(ctx context.Context, v *Vehicle) error
	UpdateStatusWithHistory(ctx context.Context, tenantID, vehicleID uuid.UUID, newStatus VehicleStatus, changedBy uuid.UUID, reason, notes *string) error
	ListStatusHistory(ctx context.Context, filter HistoryFilter) ([]VehicleStatusChange, int, error)
	CountActivePlannedRoutes(ctx context.Context, tenantID, vehicleID uuid.UUID) (int, error)
	HasActiveFixedCosts(ctx context.Context, tenantID, vehicleID uuid.UUID) (bool, error)

	CreateFixedCost(ctx context.Context, fc *VehicleFixedCost) error
	GetFixedCostByID(ctx context.Context, tenantID, id uuid.UUID) (*VehicleFixedCost, error)
	ListFixedCostsByVehicle(ctx context.Context, tenantID, vehicleID uuid.UUID, activeOnly bool) ([]VehicleFixedCost, error)
	UpdateFixedCost(ctx context.Context, fc *VehicleFixedCost) error
	TerminateFixedCost(ctx context.Context, tenantID, id uuid.UUID, effectiveUntil time.Time) error
}
