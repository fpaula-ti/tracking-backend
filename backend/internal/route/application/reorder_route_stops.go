package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// ReorderRouteStopsUseCase reorders pickup points and marks the route for human re-approval.
type ReorderRouteStopsUseCase struct {
	repo    domain.RouteRepository
	reorder domain.PickupSequenceReorderer
}

func NewReorderRouteStopsUseCase(repo domain.RouteRepository, reorder domain.PickupSequenceReorderer) *ReorderRouteStopsUseCase {
	return &ReorderRouteStopsUseCase{repo: repo, reorder: reorder}
}

func (uc *ReorderRouteStopsUseCase) Execute(ctx context.Context, tenantID, routeID uuid.UUID, pickupPointIDs []uuid.UUID) (*domain.Route, error) {
	if len(pickupPointIDs) == 0 {
		return nil, &domain.ValidationError{Field: "pickup_point_ids", Rule: "required", Message: "pickup_point_ids is required"}
	}
	if err := uc.reorder.ReorderPickupPointsForRoute(ctx, tenantID, routeID, pickupPointIDs); err != nil {
		return nil, err
	}
	if err := uc.repo.SetApprovalStatus(ctx, tenantID, routeID, domain.ApprovalAwaitingApproval); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, tenantID, routeID)
}
