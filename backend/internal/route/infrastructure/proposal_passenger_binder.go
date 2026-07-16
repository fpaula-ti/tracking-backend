package infrastructure

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	routedomain "github.com/FlavioVilaca/tracking/internal/route/domain"
)

// ProposalPassengerBinderPostgres implements route.domain.ProposalPassengerBinder using module 07 tables.
type ProposalPassengerBinderPostgres struct{ db *pgxpool.Pool }

// NewProposalPassengerBinder constructs the binder.
func NewProposalPassengerBinder(db *pgxpool.Pool) *ProposalPassengerBinderPostgres {
	return &ProposalPassengerBinderPostgres{db: db}
}

// CreateFactoryStop is a no-op — factory waypoint is not persisted in pickup_points (RN-08.25).
func (b *ProposalPassengerBinderPostgres) CreateFactoryStop(_ context.Context, _, _ uuid.UUID, _ int, _, _ float64) error {
	return nil
}

// AssignPassengersToRoute appends pickup stops and assigns sem-rota passengers (manual fit / redistribute).
func (b *ProposalPassengerBinderPostgres) AssignPassengersToRoute(ctx context.Context, tenantID, routeID uuid.UUID, groups []routedomain.ProposedPickupStop) error {
	var maxSeq int
	if err := b.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(sequence_order), 0) FROM pickup_points
		WHERE tenant_id = $1 AND route_id = $2`, tenantID, routeID).Scan(&maxSeq); err != nil {
		return err
	}
	seq := maxSeq
	for _, g := range groups {
		seq++
		if _, err := b.CreatePickupAndAssignBagPassengers(ctx, tenantID, routeID, seq, g.Lat, g.Lng, g.PassengerIDs); err != nil {
			return err
		}
	}
	return nil
}

// CreatePickupAndAssignBagPassengers inserts pickup and assigns passengers (route_id + pickup_point_id).
func (b *ProposalPassengerBinderPostgres) CreatePickupAndAssignBagPassengers(ctx context.Context, tenantID, routeID uuid.UUID, seq int, lat, lng float64, passengerIDs []uuid.UUID) (uuid.UUID, error) {
	if len(passengerIDs) == 0 {
		return uuid.Nil, fmt.Errorf("no passengers to assign")
	}
	pickupID := uuid.New()
	tx, err := b.db.Begin(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	var committed bool
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	ref := fmt.Sprintf("%.5f, %.5f", lat, lng)
	const insPP = `
		INSERT INTO pickup_points (
			id, tenant_id, route_id, sequence_order, reference_name, address_description, lat, lng
		) VALUES ($1,$2,$3,$4,$5,NULL,$6::numeric,$7::numeric)`
	if _, err := tx.Exec(ctx, insPP, pickupID, tenantID, routeID, seq, ref, lat, lng); err != nil {
		return uuid.Nil, err
	}
	const upd = `
		UPDATE passengers
		SET route_id = $3, pickup_point_id = $4, updated_at = now()
		WHERE tenant_id = $1 AND id = $2 AND client_id = (
			SELECT client_id FROM routes WHERE tenant_id = $1 AND id = $3
		) AND route_id IS NULL AND status = 'active'`
	for _, pid := range passengerIDs {
		tag, err := tx.Exec(ctx, upd, tenantID, pid, routeID, pickupID)
		if err != nil {
			return uuid.Nil, err
		}
		if tag.RowsAffected() != 1 {
			return uuid.Nil, fmt.Errorf("passenger %s not sem rota or wrong client", pid)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, err
	}
	committed = true
	return pickupID, nil
}

// UnassignPassengersForRoute clears route allocation and deletes pickup points on the route.
func (b *ProposalPassengerBinderPostgres) UnassignPassengersForRoute(ctx context.Context, tenantID, routeID uuid.UUID) error {
	tx, err := b.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		UPDATE passengers
		SET route_id = NULL, pickup_point_id = NULL, updated_at = now()
		WHERE tenant_id = $1 AND route_id = $2`, tenantID, routeID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM pickup_points WHERE tenant_id = $1 AND route_id = $2`, tenantID, routeID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

var _ routedomain.ProposalPassengerBinder = (*ProposalPassengerBinderPostgres)(nil)
