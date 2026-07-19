package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/carrier/domain"
)

// GetCarrierUseCase loads a carrier by id.
type GetCarrierUseCase struct {
	repo domain.Repository
}

// NewGetCarrierUseCase constructs the use case.
func NewGetCarrierUseCase(repo domain.Repository) *GetCarrierUseCase {
	return &GetCarrierUseCase{repo: repo}
}

// Execute returns the carrier or not-found error.
func (uc *GetCarrierUseCase) Execute(ctx context.Context, tenantID, id uuid.UUID) (*domain.Carrier, error) {
	return uc.repo.GetByID(ctx, tenantID, id)
}
