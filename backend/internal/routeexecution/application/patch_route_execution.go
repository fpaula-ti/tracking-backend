package application

import (
	"context"

	"github.com/google/uuid"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

// PatchRouteExecutionInput is the admin/office payload for PATCH /route-executions/{id}.
type PatchRouteExecutionInput struct {
	EffectiveDriverID *uuid.UUID
	Status            *rexecd.RouteExecutionStatus
}

// PatchRouteExecutionUseCase updates assignment from contingência or cancela planejamentos (RN-09.17 subset).
type PatchRouteExecutionUseCase struct {
	xr rexecd.RouteExecutionRepository
	dr rexecd.DriverReader
}

// NewPatchRouteExecutionUseCase constructs the UC.
func NewPatchRouteExecutionUseCase(xr rexecd.RouteExecutionRepository, dr rexecd.DriverReader) *PatchRouteExecutionUseCase {
	return &PatchRouteExecutionUseCase{xr: xr, dr: dr}
}

// Execute applies allowed transitions; cancel must be gated to tenant_admin/route_manager at handler level.
func (uc *PatchRouteExecutionUseCase) Execute(ctx context.Context, tenantID uuid.UUID, executionID uuid.UUID, in PatchRouteExecutionInput) (*rexecd.RouteExecution, error) {
	if in.Status != nil && in.EffectiveDriverID != nil && *in.Status == rexecd.ExecCancelled {
		return nil, rexecd.InvalidExecutionTransitionError("cannot cancel and reassign simultaneously")
	}

	ex, err := uc.xr.GetByID(ctx, tenantID, executionID)
	if err != nil || ex == nil {
		return nil, rexecd.RouteExecutionNotFoundError()
	}

	if in.Status != nil && *in.Status == rexecd.ExecCancelled {
		if ex.Status != rexecd.ExecPlanned && ex.Status != rexecd.ExecAwaitingDriver {
			return nil, rexecd.InvalidExecutionTransitionError("cancellation only from planned or awaiting_driver")
		}
		out, err := uc.xr.PatchExecution(ctx, tenantID, executionID, rexecd.RouteExecutionUpdate{Status: rexecd.ExecCancelled})
		return out, err
	}

	if in.Status != nil && *in.Status != rexecd.ExecAwaitingDriver && in.EffectiveDriverID == nil {
		return nil, rexecd.InvalidExecutionTransitionError("unsupported status patch")
	}

	if in.EffectiveDriverID != nil {
		if in.Status != nil && *in.Status != rexecd.ExecAwaitingDriver {
			return nil, rexecd.InvalidExecutionTransitionError("driver assignment pairs with awaiting_driver state")
		}
		d, err := uc.dr.GetByID(ctx, tenantID, *in.EffectiveDriverID)
		if err != nil {
			return nil, err
		}
		if d == nil || d.Status != "active" {
			return nil, rexecd.DriverInactiveBlockedError()
		}
		switch ex.Status {
		case rexecd.ExecInterruptedContingency, rexecd.ExecAwaitingDriver:
			out, err := uc.xr.UpdateAssignment(ctx, tenantID, executionID, *in.EffectiveDriverID, rexecd.ExecAwaitingDriver)
			return out, err
		default:
			return nil, rexecd.InvalidExecutionTransitionError("effective_driver assignment only during contingency hand-off")
		}
	}

	return ex, nil
}
