package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// PatchPassengerStatusUseCase toggles passenger active/inactive (passenger.manage).
type PatchPassengerStatusUseCase struct {
	repo   domain.PassengerRepository
	txRepo domain.PassengerTxRepository
}

func NewPatchPassengerStatusUseCase(repo domain.PassengerRepository, txRepo domain.PassengerTxRepository) *PatchPassengerStatusUseCase {
	return &PatchPassengerStatusUseCase{repo: repo, txRepo: txRepo}
}

func (uc *PatchPassengerStatusUseCase) Execute(ctx context.Context, tenantID, passengerID uuid.UUID, status domain.PassengerStatus) (*domain.Passenger, error) {
	if !status.Valid() {
		return nil, &domain.ValidationError{Field: "status", Rule: "enum", Message: "status must be active or inactive"}
	}
	if status == domain.PassengerStatusInactive {
		if err := uc.txRepo.DeactivatePassengerCascade(ctx, tenantID, passengerID); err != nil {
			return nil, err
		}
		return uc.repo.GetByID(ctx, tenantID, passengerID)
	}
	if err := uc.repo.UpdateStatus(ctx, tenantID, passengerID, domain.PassengerStatusActive); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, tenantID, passengerID)
}
