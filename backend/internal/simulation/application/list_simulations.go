package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

// ListSimulationsUseCase lists simulations with filters and pagination.
type ListSimulationsUseCase struct {
	repo domain.SimulationRepository
}

func NewListSimulationsUseCase(repo domain.SimulationRepository) *ListSimulationsUseCase {
	return &ListSimulationsUseCase{repo: repo}
}

type ListSimulationsInput struct {
	TenantID uuid.UUID
	Filter   domain.SimulationFilter
}

type ListSimulationsOutput struct {
	Items []domain.RouteSimulation
	Total int64
}

func (uc *ListSimulationsUseCase) Execute(ctx context.Context, in ListSimulationsInput) (*ListSimulationsOutput, error) {
	items, total, err := uc.repo.List(ctx, in.TenantID, in.Filter)
	if err != nil {
		return nil, err
	}
	return &ListSimulationsOutput{Items: items, Total: total}, nil
}
