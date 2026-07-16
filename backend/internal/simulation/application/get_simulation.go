package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

// SimulationDetail is returned by GetSimulationUseCase.
type SimulationDetail struct {
	Simulation           domain.RouteSimulation
	Result               *domain.SimulationResult
	StaleEntitiesDetected bool
	StaleEntityIDs       []uuid.UUID
}

// GetSimulationUseCase loads a simulation with optional result and stale warning (RN-14.10).
type GetSimulationUseCase struct {
	repo   domain.SimulationRepository
	stale  domain.StaleDataDetector
}

func NewGetSimulationUseCase(repo domain.SimulationRepository, stale domain.StaleDataDetector) *GetSimulationUseCase {
	return &GetSimulationUseCase{repo: repo, stale: stale}
}

func (uc *GetSimulationUseCase) Execute(ctx context.Context, tenantID, id uuid.UUID) (*SimulationDetail, error) {
	sim, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	result, err := uc.repo.GetResult(ctx, tenantID, id)
	if err != nil && err != domain.ErrSimulationResultNotFound {
		return nil, err
	}
	detail := &SimulationDetail{Simulation: *sim, Result: result}
	if uc.stale != nil {
		snaps, err := uc.repo.GetInputSnapshots(ctx, id)
		if err != nil {
			return nil, err
		}
		stale, ids, err := uc.stale.HasStaleEntities(ctx, snaps)
		if err != nil {
			return nil, err
		}
		detail.StaleEntitiesDetected = stale
		detail.StaleEntityIDs = ids
	}
	return detail, nil
}
