package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// GetRouteUseCase returns a route with computed occupancy fields.
type GetRouteUseCase struct {
	repo   domain.RouteRepository
	detail *RouteDetailBuilder
}

func NewGetRouteUseCase(repo domain.RouteRepository, detail *RouteDetailBuilder) *GetRouteUseCase {
	return &GetRouteUseCase{repo: repo, detail: detail}
}

func (uc *GetRouteUseCase) Execute(ctx context.Context, tenantID, id uuid.UUID) (RouteDetail, error) {
	rt, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return RouteDetail{}, err
	}
	return uc.detail.Build(ctx, rt, nil)
}
