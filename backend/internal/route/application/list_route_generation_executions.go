package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// ListRouteGenerationExecutionsUseCase lists motor executions for the tenant.
type ListRouteGenerationExecutionsUseCase struct {
	store domain.RouteGenerationStore
}

func NewListRouteGenerationExecutionsUseCase(store domain.RouteGenerationStore) *ListRouteGenerationExecutionsUseCase {
	return &ListRouteGenerationExecutionsUseCase{store: store}
}

type ListRouteGenerationExecutionsInput struct {
	TenantID uuid.UUID
	Status   *domain.RouteGenerationExecutionStatus
	Page     int
	Limit    int
}

type ListRouteGenerationExecutionsOutput struct {
	Items []domain.RouteGenerationExecution
	Total int
}

func (uc *ListRouteGenerationExecutionsUseCase) Execute(ctx context.Context, in ListRouteGenerationExecutionsInput) (ListRouteGenerationExecutionsOutput, error) {
	items, total, err := uc.store.ListExecutions(ctx, in.TenantID, in.Status, in.Page, in.Limit)
	if err != nil {
		return ListRouteGenerationExecutionsOutput{}, err
	}
	return ListRouteGenerationExecutionsOutput{Items: items, Total: total}, nil
}
