package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// GetRouteGenerationExecutionUseCase returns one execution with links and embedded routes.
type GetRouteGenerationExecutionUseCase struct {
	store domain.RouteGenerationStore
	repo  domain.RouteRepository
}

func NewGetRouteGenerationExecutionUseCase(store domain.RouteGenerationStore, repo domain.RouteRepository) *GetRouteGenerationExecutionUseCase {
	return &GetRouteGenerationExecutionUseCase{store: store, repo: repo}
}

// HeadExecution returns the execution row without links (for regenerate).
func (uc *GetRouteGenerationExecutionUseCase) HeadExecution(ctx context.Context, tenantID, executionID uuid.UUID) (*domain.RouteGenerationExecution, error) {
	return uc.store.GetExecution(ctx, tenantID, executionID)
}

type RouteGenerationExecutionDetail struct {
	Execution domain.RouteGenerationExecution
	Links     []RouteGenerationLinkDetail
}

type RouteGenerationLinkDetail struct {
	LinkStatus domain.RouteGenerationLinkStatus
	RouteID    uuid.UUID
	Route      *domain.Route
}

func (uc *GetRouteGenerationExecutionUseCase) Execute(ctx context.Context, tenantID, executionID uuid.UUID) (RouteGenerationExecutionDetail, error) {
	ex, err := uc.store.GetExecution(ctx, tenantID, executionID)
	if err != nil {
		return RouteGenerationExecutionDetail{}, err
	}
	links, err := uc.store.ListLinksByExecution(ctx, tenantID, executionID)
	if err != nil {
		return RouteGenerationExecutionDetail{}, err
	}
	var out []RouteGenerationLinkDetail
	for i := range links {
		lk := links[i]
		rt, err := uc.repo.GetByID(ctx, tenantID, lk.RouteID)
		if err != nil {
			return RouteGenerationExecutionDetail{}, err
		}
		out = append(out, RouteGenerationLinkDetail{
			LinkStatus: lk.LinkStatus,
			RouteID:    lk.RouteID,
			Route:      rt,
		})
	}
	return RouteGenerationExecutionDetail{Execution: *ex, Links: out}, nil
}
