package application

import (
	"context"

	"github.com/google/uuid"
)

// BulkRouteProposalsUseCase approves or rejects many routes (best-effort per id).
type BulkRouteProposalsUseCase struct {
	approve *ApproveRouteProposalUseCase
	reject  *RejectRouteProposalUseCase
}

func NewBulkRouteProposalsUseCase(approve *ApproveRouteProposalUseCase, reject *RejectRouteProposalUseCase) *BulkRouteProposalsUseCase {
	return &BulkRouteProposalsUseCase{approve: approve, reject: reject}
}

type BulkRouteProposalsInput struct {
	TenantID uuid.UUID
	RouteIDs []uuid.UUID
	Approve  bool
}

type BulkRouteProposalsOutput struct {
	Processed int
	Failed    int
}

func (uc *BulkRouteProposalsUseCase) Execute(ctx context.Context, in BulkRouteProposalsInput) (BulkRouteProposalsOutput, error) {
	var out BulkRouteProposalsOutput
	for _, id := range in.RouteIDs {
		var err error
		if in.Approve {
			_, err = uc.approve.Execute(ctx, in.TenantID, id)
		} else {
			err = uc.reject.Execute(ctx, in.TenantID, id)
		}
		if err != nil {
			out.Failed++
			continue
		}
		out.Processed++
	}
	return out, nil
}
