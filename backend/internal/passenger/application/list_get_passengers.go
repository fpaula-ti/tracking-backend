package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// ListPassengersUseCase lists passengers with filters (passenger.read).
type ListPassengersUseCase struct {
	repo domain.PassengerRepository
}

func NewListPassengersUseCase(repo domain.PassengerRepository) *ListPassengersUseCase {
	return &ListPassengersUseCase{repo: repo}
}

func (uc *ListPassengersUseCase) Execute(ctx context.Context, f domain.PassengerFilter) ([]domain.Passenger, int, error) {
	return uc.repo.List(ctx, f)
}

// GetPassengerUseCase returns one passenger (passenger.read).
type GetPassengerUseCase struct {
	repo        domain.PassengerRepository
	activReader domain.ActivationPendingReader
}

func NewGetPassengerUseCase(repo domain.PassengerRepository, ar domain.ActivationPendingReader) *GetPassengerUseCase {
	return &GetPassengerUseCase{repo: repo, activReader: ar}
}

type GetPassengerOutput struct {
	Passenger            domain.Passenger
	HasPendingActivation bool
}

func (uc *GetPassengerUseCase) Execute(ctx context.Context, tenantID, id uuid.UUID) (*GetPassengerOutput, error) {
	p, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	pending, err := uc.activReader.HasPendingActivation(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	return &GetPassengerOutput{Passenger: *p, HasPendingActivation: pending}, nil
}
