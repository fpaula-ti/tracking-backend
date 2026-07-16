package infrastructure

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const pickupSequenceScratchOffset = 100000

// RecompactPickupSequencesInTx renumbers sequence_order to 1..n for all points on a route.
func RecompactPickupSequencesInTx(ctx context.Context, tx pgx.Tx, tenantID, routeID uuid.UUID) error {
	rows, err := tx.Query(ctx, `
		SELECT id FROM pickup_points
		WHERE tenant_id = $1 AND route_id = $2
		ORDER BY sequence_order ASC, id ASC`,
		tenantID, routeID,
	)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		UPDATE pickup_points SET sequence_order = sequence_order + $3, updated_at = now()
		WHERE tenant_id = $1 AND route_id = $2`,
		tenantID, routeID, pickupSequenceScratchOffset,
	); err != nil {
		return err
	}
	for i, id := range ids {
		if _, err := tx.Exec(ctx, `
			UPDATE pickup_points SET sequence_order = $3, updated_at = now()
			WHERE tenant_id = $1 AND id = $2`,
			tenantID, id, i+1,
		); err != nil {
			return err
		}
	}
	return nil
}

// DeleteOrphanPickupInTx removes pickup when no active passengers reference it (RN-07.21).
func DeleteOrphanPickupInTx(ctx context.Context, tx pgx.Tx, tenantID, pickupID, routeID uuid.UUID) error {
	var nActive int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM passengers
		WHERE tenant_id = $1 AND pickup_point_id = $2 AND status = 'active'`,
		tenantID, pickupID,
	).Scan(&nActive); err != nil {
		return err
	}
	if nActive > 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `DELETE FROM pickup_points WHERE tenant_id = $1 AND id = $2`, tenantID, pickupID); err != nil {
		return err
	}
	return RecompactPickupSequencesInTx(ctx, tx, tenantID, routeID)
}
