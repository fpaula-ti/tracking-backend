package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/driver/domain"
)

// PatchDriverStatusOutput returns the driver and optional warnings (RN-06.3).
type PatchDriverStatusOutput struct {
	Driver   *domain.Driver
	Warnings []string
}

// PatchDriverStatusUseCase toggles active/inactive with token revocation on deactivate (RN-06.3, RN-06.4).
type PatchDriverStatusUseCase struct {
	repo domain.DriverRepository
}

func NewPatchDriverStatusUseCase(repo domain.DriverRepository) *PatchDriverStatusUseCase {
	return &PatchDriverStatusUseCase{repo: repo}
}

func (uc *PatchDriverStatusUseCase) Execute(ctx context.Context, tenantID, id uuid.UUID, to domain.DriverStatus) (*PatchDriverStatusOutput, error) {
	if !to.Valid() {
		return nil, &domain.ValidationError{Field: "status", Rule: "enum", Message: "status must be active or inactive"}
	}
	cur, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if cur.Status == to {
		return nil, &domain.InvalidDriverStatusTransitionError{From: cur.Status, To: to}
	}

	var warnings []string
	if to == domain.DriverStatusInactive {
		n, err := uc.repo.HasActivePlannedRoutes(ctx, tenantID, id)
		if err != nil {
			return nil, err
		}
		if n > 0 {
			warnings = append(warnings, "driver_has_active_planned_routes")
		}
		if err := uc.repo.SetInactiveRevokeTokens(ctx, tenantID, id, cur.UserID); err != nil {
			return nil, err
		}
	} else {
		if err := uc.repo.UpdateStatus(ctx, tenantID, id, to); err != nil {
			return nil, err
		}
	}

	out, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	return &PatchDriverStatusOutput{Driver: out, Warnings: warnings}, nil
}
