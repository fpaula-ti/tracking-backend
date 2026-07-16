package application

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

// CreateSimulationUseCase validates scope and persists a generated simulation (RN-14.6, RN-14.14, RN-14.3).
type CreateSimulationUseCase struct {
	repo       domain.SimulationRepository
	routes     domain.RouteReader
	passengers domain.PassengerReader
	vehicles   domain.VehicleReader
	jobs       domain.JobPublisher
	audit      auditdomain.Recorder
}

func NewCreateSimulationUseCase(
	repo domain.SimulationRepository,
	routes domain.RouteReader,
	passengers domain.PassengerReader,
	vehicles domain.VehicleReader,
	jobs domain.JobPublisher,
	audit auditdomain.Recorder,
) *CreateSimulationUseCase {
	return &CreateSimulationUseCase{
		repo: repo, routes: routes, passengers: passengers, vehicles: vehicles, jobs: jobs, audit: audit,
	}
}

type CreateSimulationInput struct {
	TenantID       uuid.UUID
	ClientID       uuid.UUID
	Name           string
	Description    string
	SimulationType domain.SimulationType
	InputRouteIDs  []uuid.UUID
	Parameters     json.RawMessage
	CreatedBy      uuid.UUID
}

// Execute validates routes belong to the client, checks capacity, saves snapshots and enqueues generation.
func (uc *CreateSimulationUseCase) Execute(ctx context.Context, in CreateSimulationInput) (*domain.RouteSimulation, error) {
	sim, err := domain.NewRouteSimulation(
		in.TenantID, in.ClientID, in.Name, in.Description,
		in.SimulationType, in.InputRouteIDs, in.Parameters, in.CreatedBy,
	)
	if err != nil {
		return nil, err
	}

	routes, err := uc.routes.GetRoutesForSimulation(ctx, in.TenantID, in.ClientID, in.InputRouteIDs)
	if err != nil {
		return nil, err
	}
	if len(routes) != len(in.InputRouteIDs) {
		return nil, domain.ErrCrossClientRoute
	}

	passengers, err := uc.passengers.GetActivePassengersByRoute(ctx, in.TenantID, in.InputRouteIDs)
	if err != nil {
		return nil, err
	}
	vehicleIDs := make([]uuid.UUID, 0, len(routes))
	for _, r := range routes {
		vehicleIDs = append(vehicleIDs, r.VehicleID)
	}
	capacities, err := uc.vehicles.GetCapacities(ctx, in.TenantID, vehicleIDs)
	if err != nil {
		return nil, err
	}
	if err := validateRouteCapacities(routes, passengers, capacities); err != nil {
		return nil, err
	}

	snaps := buildInputSnapshots(sim, routes, passengers)
	if err := uc.repo.Create(ctx, sim); err != nil {
		return nil, err
	}
	if len(snaps) > 0 {
		if err := uc.repo.SaveInputSnapshots(ctx, snaps); err != nil {
			return nil, err
		}
	}
	if uc.jobs != nil {
		_ = uc.jobs.EnqueueGeneration(ctx, in.TenantID, sim.ID)
	}
	if uc.audit != nil {
		tid := in.TenantID
		sid := sim.ID
		diff, _ := json.Marshal(map[string]any{
			"simulation_type": string(sim.SimulationType),
			"client_id":       sim.ClientID.String(),
			"status":          string(sim.Status),
		})
		uc.audit.Record(ctx, auditdomain.Event{
			TenantID:      &tid,
			ActorUserID:   in.CreatedBy,
			ActorRole:     middleware.UserRoleFromContext(ctx),
			Action:        "create",
			EntityType:    "route_simulation",
			EntityID:      &sid,
			DiffJSON:      diff,
			CorrelationID: middleware.CorrelationIDFromContext(ctx),
		})
	}
	return sim, nil
}

func validateRouteCapacities(routes []domain.RouteInput, passengers []domain.PassengerInput, capacities map[uuid.UUID]int) error {
	counts := map[uuid.UUID]int{}
	for _, p := range passengers {
		counts[p.RouteID]++
	}
	for _, r := range routes {
		cap, ok := capacities[r.VehicleID]
		if !ok {
			continue
		}
		if counts[r.ID] > cap {
			return domain.ErrCapacityExceeded
		}
	}
	return nil
}

func buildInputSnapshots(sim *domain.RouteSimulation, routes []domain.RouteInput, passengers []domain.PassengerInput) []domain.InputSnapshot {
	var snaps []domain.InputSnapshot
	for _, r := range routes {
		snaps = append(snaps, domain.InputSnapshot{
			ID: uuid.New(), TenantID: sim.TenantID, SimulationID: sim.ID,
			EntityType: domain.EntityTypeRoute, EntityID: r.ID, CapturedEntityUpdatedAt: r.UpdatedAt,
		})
		snaps = append(snaps, domain.InputSnapshot{
			ID: uuid.New(), TenantID: sim.TenantID, SimulationID: sim.ID,
			EntityType: domain.EntityTypeVehicle, EntityID: r.VehicleID, CapturedEntityUpdatedAt: r.UpdatedAt,
		})
	}
	for _, p := range passengers {
		snaps = append(snaps, domain.InputSnapshot{
			ID: uuid.New(), TenantID: sim.TenantID, SimulationID: sim.ID,
			EntityType: domain.EntityTypePassenger, EntityID: p.ID, CapturedEntityUpdatedAt: p.UpdatedAt,
		})
		if p.PickupPointID != nil {
			snaps = append(snaps, domain.InputSnapshot{
				ID: uuid.New(), TenantID: sim.TenantID, SimulationID: sim.ID,
				EntityType: domain.EntityTypePickupPoint, EntityID: *p.PickupPointID, CapturedEntityUpdatedAt: p.UpdatedAt,
			})
		}
	}
	return snaps
}
