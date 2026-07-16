package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

// GetVehicleUseCase loads a single vehicle with computed flags.
type GetVehicleUseCase struct {
	repo domain.Repository
}

// NewGetVehicleUseCase constructs the use case.
func NewGetVehicleUseCase(repo domain.Repository) *GetVehicleUseCase {
	return &GetVehicleUseCase{repo: repo}
}

// GetVehicleOutput includes optional operational hints.
type GetVehicleOutput struct {
	Vehicle                 *domain.Vehicle
	ActivePlannedRouteCount int
	HasActiveFixedCosts     bool
}

// Execute returns the vehicle or VehicleNotFoundError.
func (uc *GetVehicleUseCase) Execute(ctx context.Context, tenantID, id uuid.UUID) (GetVehicleOutput, error) {
	v, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return GetVehicleOutput{}, err
	}
	n, err := uc.repo.CountActivePlannedRoutes(ctx, tenantID, id)
	if err != nil {
		return GetVehicleOutput{}, err
	}
	hasFC, err := uc.repo.HasActiveFixedCosts(ctx, tenantID, id)
	if err != nil {
		return GetVehicleOutput{}, err
	}
	return GetVehicleOutput{Vehicle: v, ActivePlannedRouteCount: n, HasActiveFixedCosts: hasFC}, nil
}
