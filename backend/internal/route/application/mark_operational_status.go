package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// MarkRouteOperationalStatusUseCase is the only application path that mutates routes.operational_status.
type MarkRouteOperationalStatusUseCase struct {
	repo domain.RouteRepository
}

func NewMarkRouteOperationalStatusUseCase(repo domain.RouteRepository) *MarkRouteOperationalStatusUseCase {
	return &MarkRouteOperationalStatusUseCase{repo: repo}
}

// MarkOperationalInput is consumed by the M03 port adapter and the finalize worker.
type MarkOperationalInput struct {
	TenantID uuid.UUID
	RouteID  uuid.UUID
	Target   domain.OperationalStatus
}

func transitionAllowed(from, to domain.OperationalStatus) bool {
	if from == to {
		return true
	}
	switch {
	case from == domain.OperationalInactive && to == domain.OperationalActive:
		return true
	case from == domain.OperationalInactivePending && to == domain.OperationalActive:
		return true
	case from == domain.OperationalInactivePending && to == domain.OperationalInactive:
		return true
	case from == domain.OperationalActive && to == domain.OperationalInactivePending:
		return true
	default:
		return false
	}
}

// Execute applies an operational_status transition if allowed (idempotent when already at target).
func (uc *MarkRouteOperationalStatusUseCase) Execute(ctx context.Context, in MarkOperationalInput) error {
	if !in.Target.Valid() {
		return &domain.ValidationError{Field: "operational_status", Rule: "invalid", Message: "invalid operational status"}
	}
	rt, err := uc.repo.GetByID(ctx, in.TenantID, in.RouteID)
	if err != nil {
		return err
	}
	if rt.OperationalStatus == in.Target {
		return nil
	}
	if !transitionAllowed(rt.OperationalStatus, in.Target) {
		return &domain.InvalidOperationalTransitionError{From: rt.OperationalStatus, To: in.Target}
	}
	return uc.repo.SetOperationalStatus(ctx, in.TenantID, in.RouteID, in.Target)
}
