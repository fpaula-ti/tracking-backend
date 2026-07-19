package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/carrier/domain"
)

// PatchCarrierStatusOutput returns the carrier after status change.
type PatchCarrierStatusOutput struct {
	Carrier *domain.Carrier
}

// PatchCarrierStatusUseCase toggles active/inactive (RN-03.6 soft delete).
type PatchCarrierStatusUseCase struct {
	repo domain.Repository
}

// NewPatchCarrierStatusUseCase constructs the use case.
func NewPatchCarrierStatusUseCase(repo domain.Repository) *PatchCarrierStatusUseCase {
	return &PatchCarrierStatusUseCase{repo: repo}
}

// Execute applies status change; same status is a no-op.
func (uc *PatchCarrierStatusUseCase) Execute(ctx context.Context, tenantID, id uuid.UUID, to domain.CarrierStatus) (PatchCarrierStatusOutput, error) {
	if !to.Valid() {
		return PatchCarrierStatusOutput{}, &domain.ValidationError{Field: "status", Rule: "invalid", Message: "invalid status value"}
	}

	cur, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return PatchCarrierStatusOutput{}, err
	}
	if cur.Status == to {
		return PatchCarrierStatusOutput{Carrier: cur}, nil
	}

	if err := uc.repo.UpdateStatus(ctx, tenantID, id, to); err != nil {
		return PatchCarrierStatusOutput{}, err
	}

	out, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return PatchCarrierStatusOutput{}, err
	}
	return PatchCarrierStatusOutput{Carrier: out}, nil
}
