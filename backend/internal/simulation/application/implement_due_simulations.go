package application

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

// ImplementDueSimulationsUseCase implements scheduled simulations (RN-14.8, RN-14.11, RN-14.12).
type ImplementDueSimulationsUseCase struct {
	repo    domain.SimulationRepository
	applier domain.ProductionApplier
	push    domain.PushDispatcher
	audit   auditdomain.Recorder
}

func NewImplementDueSimulationsUseCase(
	repo domain.SimulationRepository,
	applier domain.ProductionApplier,
	push domain.PushDispatcher,
	audit auditdomain.Recorder,
) *ImplementDueSimulationsUseCase {
	return &ImplementDueSimulationsUseCase{repo: repo, applier: applier, push: push, audit: audit}
}

func (uc *ImplementDueSimulationsUseCase) RunOnce(ctx context.Context, today time.Time) error {
	if uc.repo == nil {
		return errors.New("nil simulation repository")
	}
	due, err := uc.repo.GetScheduledDue(ctx, today)
	if err != nil {
		return err
	}
	for _, sim := range due {
		if err := uc.implementOne(ctx, sim); err != nil {
			slog.Error("simulation implementation failed", "simulation_id", sim.ID, "tenant_id", sim.TenantID, "err", err)
		}
	}
	return nil
}

func (uc *ImplementDueSimulationsUseCase) implementOne(ctx context.Context, sim domain.RouteSimulation) error {
	if sim.ImplementedAt != nil {
		return nil
	}
	result, err := uc.repo.GetResult(ctx, sim.TenantID, sim.ID)
	if err != nil {
		return err
	}
	if uc.applier != nil {
		if err := uc.applier.Apply(ctx, sim, *result); err != nil && !errors.Is(err, domain.ErrProductionApplyNotImplemented) {
			return err
		}
	}
	implementedBy := sim.CreatedBy
	if err := uc.repo.MarkImplemented(ctx, sim.TenantID, sim.ID, implementedBy, time.Now().UTC()); err != nil {
		return err
	}
	if uc.audit != nil {
		tid := sim.TenantID
		sid := sim.ID
		diff, _ := json.Marshal(map[string]any{
			"status": map[string]any{"from": string(domain.StatusScheduled), "to": string(domain.StatusImplemented)},
		})
		uc.audit.Record(ctx, auditdomain.Event{
			TenantID:    &tid,
			ActorUserID: implementedBy,
			ActorRole:   auditdomain.ActorRoleSimulationWorker,
			Action:      "update",
			EntityType:  "route_simulation",
			EntityID:    &sid,
			DiffJSON:    diff,
		})
	}
	if uc.push != nil {
		if err := uc.push.NotifyImplementation(ctx, sim.TenantID, sim, *result); err != nil {
			return err
		}
	}
	return nil
}
