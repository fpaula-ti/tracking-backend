package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// RejectRouteProposalUseCase rejects a draft proposal route (no reason persisted).
type RejectRouteProposalUseCase struct {
	repo  domain.RouteRepository
	store domain.RouteGenerationStore
}

func NewRejectRouteProposalUseCase(repo domain.RouteRepository, store domain.RouteGenerationStore) *RejectRouteProposalUseCase {
	return &RejectRouteProposalUseCase{repo: repo, store: store}
}

func (uc *RejectRouteProposalUseCase) Execute(ctx context.Context, tenantID, routeID uuid.UUID) error {
	rt, err := uc.repo.GetByID(ctx, tenantID, routeID)
	if err != nil {
		return err
	}
	if rt.Status != domain.RouteStatusDraft || rt.ApprovalStatus != domain.ApprovalAwaitingApproval {
		return &domain.RouteProposalStateError{}
	}
	execID, err := uc.store.PendingExecutionForRoute(ctx, tenantID, routeID)
	if err != nil {
		return err
	}
	if err := uc.repo.HardDeleteProposalRoute(ctx, tenantID, routeID); err != nil {
		return err
	}
	if err := uc.maybeCloseExecution(ctx, tenantID, execID); err != nil {
		return err
	}
	return nil
}

func (uc *RejectRouteProposalUseCase) maybeCloseExecution(ctx context.Context, tenantID, execID uuid.UUID) error {
	n, err := uc.store.CountPendingLinks(ctx, tenantID, execID)
	if err != nil {
		return err
	}
	if n == 0 {
		return uc.store.SetExecutionStatus(ctx, tenantID, execID, domain.RouteGenerationExecutionClosed)
	}
	return nil
}
