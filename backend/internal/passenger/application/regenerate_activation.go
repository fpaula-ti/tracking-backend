package application

import (
	"context"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// RegenerateActivationUseCase issues a new activation code (passenger.manage).
type RegenerateActivationUseCase struct {
	repo   domain.PassengerRepository
	txRepo domain.PassengerTxRepository
}

func NewRegenerateActivationUseCase(repo domain.PassengerRepository, txRepo domain.PassengerTxRepository) *RegenerateActivationUseCase {
	return &RegenerateActivationUseCase{repo: repo, txRepo: txRepo}
}

type RegenerateActivationOutput struct {
	ActivationCode string
}

func (uc *RegenerateActivationUseCase) Execute(ctx context.Context, tenantID, passengerID uuid.UUID) (*RegenerateActivationOutput, error) {
	p, err := uc.repo.GetByID(ctx, tenantID, passengerID)
	if err != nil {
		return nil, err
	}
	raw, err := generatePassengerActivationRawCode(6)
	if err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(raw), 12)
	if err != nil {
		return nil, err
	}
	if err := uc.txRepo.RegenerateActivationCode(ctx, tenantID, p.UserID, string(hash)); err != nil {
		return nil, err
	}
	return &RegenerateActivationOutput{ActivationCode: raw}, nil
}
