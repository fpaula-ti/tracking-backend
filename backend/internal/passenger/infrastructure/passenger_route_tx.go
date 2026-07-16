package infrastructure

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// PassengerRouteTxPostgres handles multi-step passenger route/pickup mutations.
type PassengerRouteTxPostgres struct {
	db *pgxpool.Pool
}

// NewPassengerRouteTx constructs the helper.
func NewPassengerRouteTx(db *pgxpool.Pool) *PassengerRouteTxPostgres {
	return &PassengerRouteTxPostgres{db: db}
}

// MovePassengerToRoute updates route/pickup and deletes orphan pickup on source route (RN-07.19).
func (r *PassengerRouteTxPostgres) MovePassengerToRoute(
	ctx context.Context,
	tenantID, passengerID, targetRouteID uuid.UUID,
	pickupPointID *uuid.UUID,
) error {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var oldPickupID *uuid.UUID
	var oldRouteID *uuid.UUID
	if err := tx.QueryRow(ctx, `
		SELECT pickup_point_id, route_id FROM passengers
		WHERE tenant_id = $1 AND id = $2 FOR UPDATE`,
		tenantID, passengerID,
	).Scan(&oldPickupID, &oldRouteID); err != nil {
		if err == pgx.ErrNoRows {
			return &domain.PassengerNotFoundError{}
		}
		return err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE passengers SET route_id = $3, pickup_point_id = $4, updated_at = now()
		WHERE tenant_id = $1 AND id = $2`,
		tenantID, passengerID, targetRouteID, pickupPointID,
	); err != nil {
		return err
	}

	if oldPickupID != nil {
		var ppRouteID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT route_id FROM pickup_points WHERE tenant_id = $1 AND id = $2`, tenantID, *oldPickupID).Scan(&ppRouteID); err == nil {
			if err := DeleteOrphanPickupInTx(ctx, tx, tenantID, *oldPickupID, ppRouteID); err != nil {
				return err
			}
		}
	}

	return tx.Commit(ctx)
}

// CreatePickupAndAssignPassengers creates pickup and links active passengers (RN-07.21).
func (r *PassengerRouteTxPostgres) CreatePickupAndAssignPassengers(
	ctx context.Context,
	pp *domain.PickupPoint,
	passengerIDs []uuid.UUID,
) error {
	if len(passengerIDs) == 0 {
		return &domain.ValidationError{Field: "passenger_ids", Rule: "required", Message: "at least one passenger_id required"}
	}
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO pickup_points (
			id, tenant_id, route_id, sequence_order, reference_name, address_description, lat, lng
		) VALUES ($1,$2,$3,$4,$5,$6,$7::numeric,$8::numeric)`,
		pp.ID, pp.TenantID, pp.RouteID, pp.SequenceOrder, pp.ReferenceName, pp.AddressDescription, pp.Lat, pp.Lng,
	); err != nil {
		return err
	}

	for _, pid := range passengerIDs {
		tag, err := tx.Exec(ctx, `
			UPDATE passengers
			SET route_id = $3, pickup_point_id = $4, updated_at = now()
			WHERE tenant_id = $1 AND id = $2 AND status = 'active'
			  AND (route_id IS NULL OR route_id = $3)`,
			pp.TenantID, pid, pp.RouteID, pp.ID,
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return &domain.ValidationError{Field: "passenger_ids", Rule: "invalid", Message: "passenger not eligible for assignment"}
		}
	}

	if err := tx.QueryRow(ctx, `
		SELECT created_at, updated_at FROM pickup_points WHERE tenant_id = $1 AND id = $2`,
		pp.TenantID, pp.ID,
	).Scan(&pp.CreatedAt, &pp.UpdatedAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
