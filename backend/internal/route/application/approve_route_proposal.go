package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// ApproveRouteProposalUseCase approves one proposed route.
type ApproveRouteProposalUseCase struct {
	repo  domain.RouteRepository
	store domain.RouteGenerationStore
}

func NewApproveRouteProposalUseCase(repo domain.RouteRepository, store domain.RouteGenerationStore) *ApproveRouteProposalUseCase {
	return &ApproveRouteProposalUseCase{repo: repo, store: store}
}

func (uc *ApproveRouteProposalUseCase) Execute(ctx context.Context, tenantID, routeID uuid.UUID) (*domain.Route, error) {
	rt, err := uc.repo.GetByID(ctx, tenantID, routeID)
	if err != nil {
		return nil, err
	}
	if rt.Status != domain.RouteStatusDraft || rt.ApprovalStatus != domain.ApprovalAwaitingApproval {
		return nil, &domain.RouteProposalStateError{}
	}
	execID, err := uc.store.PendingExecutionForRoute(ctx, tenantID, routeID)
	if err != nil {
		return nil, err
	}
	if err := uc.repo.SetApprovalStatus(ctx, tenantID, routeID, domain.ApprovalApproved); err != nil {
		return nil, err
	}
	if err := uc.store.UpdateLinkStatus(ctx, tenantID, execID, routeID, domain.RouteGenerationLinkApproved); err != nil {
		return nil, err
	}
	if err := uc.maybeCloseExecution(ctx, tenantID, execID); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, tenantID, routeID)
}

func (uc *ApproveRouteProposalUseCase) maybeCloseExecution(ctx context.Context, tenantID, execID uuid.UUID) error {
	n, err := uc.store.CountPendingLinks(ctx, tenantID, execID)
	if err != nil {
		return err
	}
	if n == 0 {
		return uc.store.SetExecutionStatus(ctx, tenantID, execID, domain.RouteGenerationExecutionClosed)
	}
	return nil
}
