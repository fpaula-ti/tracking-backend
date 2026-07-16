package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/driver/domain"
)

// GetDriverUseCase loads a driver by tenant + id.
type GetDriverUseCase struct {
	repo domain.DriverRepository
}

func NewGetDriverUseCase(repo domain.DriverRepository) *GetDriverUseCase {
	return &GetDriverUseCase{repo: repo}
}

// Execute returns the driver and active planned route count (module 08 when present).
func (uc *GetDriverUseCase) Execute(ctx context.Context, tenantID, id uuid.UUID) (*domain.Driver, int, error) {
	d, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, 0, err
	}
	n, err := uc.repo.HasActivePlannedRoutes(ctx, tenantID, id)
	if err != nil {
		return nil, 0, err
	}
	return d, n, nil
}
