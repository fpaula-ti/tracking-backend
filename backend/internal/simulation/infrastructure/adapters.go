package infrastructure

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	notifapp "github.com/FlavioVilaca/tracking/internal/platform/notification/application"
	notifdomain "github.com/FlavioVilaca/tracking/internal/platform/notification/domain"
	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

// PushDispatcherAdapter sends FCM notifications on simulation implementation (RN-14.12).
type PushDispatcherAdapter struct {
	pool *pgxpool.Pool
	push notifapp.PushDispatcher
}

func NewPushDispatcherAdapter(pool *pgxpool.Pool, push notifapp.PushDispatcher) *PushDispatcherAdapter {
	return &PushDispatcherAdapter{pool: pool, push: push}
}

func (a *PushDispatcherAdapter) NotifyImplementation(ctx context.Context, tenantID uuid.UUID, sim domain.RouteSimulation, _ domain.SimulationResult) error {
	if a == nil || a.push == nil || a.pool == nil {
		return nil
	}
	driverUsers, err := a.listDriverUserIDs(ctx, tenantID, sim.InputRouteIDs)
	if err != nil {
		return err
	}
	passengerUsers, err := a.listPassengerUserIDs(ctx, tenantID, sim.InputRouteIDs)
	if err != nil {
		return err
	}
	effective := sim.ScheduledImplementOn
	if effective == nil {
		now := sim.UpdatedAt
		effective = &now
	}
	params := notifdomain.RouteChangeParams{
		EffectiveDate: *effective,
		RouteName:     sim.Name,
	}
	if len(driverUsers) > 0 {
		if err := a.push.SendRouteChangeToDrivers(ctx, tenantID, driverUsers, params); err != nil {
			return err
		}
	}
	if len(passengerUsers) > 0 {
		if err := a.push.SendRouteChangeToPassengers(ctx, tenantID, passengerUsers, params); err != nil {
			return err
		}
	}
	return nil
}

func (a *PushDispatcherAdapter) listDriverUserIDs(ctx context.Context, tenantID uuid.UUID, routeIDs []uuid.UUID) ([]uuid.UUID, error) {
	rows, err := a.pool.Query(ctx, `
		SELECT DISTINCT d.user_id
		FROM routes r
		INNER JOIN drivers d ON d.id = r.driver_id AND d.tenant_id = r.tenant_id
		WHERE r.tenant_id = $1 AND r.id = ANY($2::uuid[])
	`, tenantID, routeIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanUUIDs(rows)
}

func (a *PushDispatcherAdapter) listPassengerUserIDs(ctx context.Context, tenantID uuid.UUID, routeIDs []uuid.UUID) ([]uuid.UUID, error) {
	rows, err := a.pool.Query(ctx, `
		SELECT DISTINCT p.user_id
		FROM passengers p
		LEFT JOIN pickup_points pp ON pp.id = p.pickup_point_id AND pp.tenant_id = p.tenant_id
		WHERE p.tenant_id = $1
		  AND p.status = 'active'
		  AND COALESCE(p.route_id, pp.route_id) = ANY($2::uuid[])
	`, tenantID, routeIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanUUIDs(rows)
}

type uuidScanner interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}

func scanUUIDs(rows uuidScanner) ([]uuid.UUID, error) {
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ProductionApplierStub defers physical apply to follow-up (D1).
type ProductionApplierStub struct{}

func (ProductionApplierStub) Apply(context.Context, domain.RouteSimulation, domain.SimulationResult) error {
	return domain.ErrProductionApplyNotImplemented
}

// JobPublisherAdapter wraps the in-process generation runner.
type JobPublisherAdapter struct {
	runner domain.JobPublisher
}

func NewJobPublisherAdapter(runner domain.JobPublisher) *JobPublisherAdapter {
	return &JobPublisherAdapter{runner: runner}
}

func (a *JobPublisherAdapter) EnqueueGeneration(ctx context.Context, tenantID, simulationID uuid.UUID) error {
	if a == nil || a.runner == nil {
		return nil
	}
	return a.runner.EnqueueGeneration(ctx, tenantID, simulationID)
}
