package application

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

// PatchSimulationUseCase applies validated lifecycle transitions (RN-14.2).
type PatchSimulationUseCase struct {
	repo  domain.SimulationRepository
	audit auditdomain.Recorder
}

func NewPatchSimulationUseCase(repo domain.SimulationRepository, audit auditdomain.Recorder) *PatchSimulationUseCase {
	return &PatchSimulationUseCase{repo: repo, audit: audit}
}

type PatchSimulationInput struct {
	TenantID             uuid.UUID
	SimulationID         uuid.UUID
	ToStatus             domain.Status
	RejectionReason      *string
	DiscardReason        *string
	FactoryApprovalNotes *string
	ScheduledImplementOn *time.Time
}

func (uc *PatchSimulationUseCase) Execute(ctx context.Context, in PatchSimulationInput) (*domain.RouteSimulation, error) {
	sim, err := uc.repo.GetByID(ctx, in.TenantID, in.SimulationID)
	if err != nil {
		return nil, err
	}
	hasPDF := false
	if res, err := uc.repo.GetResult(ctx, in.TenantID, in.SimulationID); err == nil && res != nil {
		hasPDF = res.ProposalPDFInternalS3Key != nil && *res.ProposalPDFInternalS3Key != "" &&
			res.ProposalPDFFactoryS3Key != nil && *res.ProposalPDFFactoryS3Key != ""
	}
	if err := domain.ValidateTransition(sim.Status, in.ToStatus, domain.TransitionInput{
		HasPDF:               hasPDF,
		RejectionReason:      in.RejectionReason,
		DiscardReason:        in.DiscardReason,
		FactoryApprovalNotes: in.FactoryApprovalNotes,
		ScheduledImplementOn: in.ScheduledImplementOn,
	}); err != nil {
		return nil, err
	}
	if err := uc.repo.UpdateStatus(ctx, in.TenantID, in.SimulationID, domain.StatusTransition{
		To:                   in.ToStatus,
		RejectionReason:      in.RejectionReason,
		DiscardReason:        in.DiscardReason,
		FactoryApprovalNotes: in.FactoryApprovalNotes,
		ScheduledImplementOn: in.ScheduledImplementOn,
	}); err != nil {
		return nil, err
	}
	updated, err := uc.repo.GetByID(ctx, in.TenantID, in.SimulationID)
	if err != nil {
		return nil, err
	}
	if uc.audit != nil {
		tid := in.TenantID
		sid := in.SimulationID
		diff, _ := json.Marshal(map[string]any{
			"status": map[string]any{"from": string(sim.Status), "to": string(updated.Status)},
		})
		uc.audit.Record(ctx, auditdomain.Event{
			TenantID:      &tid,
			ActorUserID:   middleware.UserIDFromContext(ctx),
			ActorRole:     middleware.UserRoleFromContext(ctx),
			Action:        "update",
			EntityType:    "route_simulation",
			EntityID:      &sid,
			DiffJSON:      diff,
			CorrelationID: middleware.CorrelationIDFromContext(ctx),
		})
	}
	return updated, nil
}
