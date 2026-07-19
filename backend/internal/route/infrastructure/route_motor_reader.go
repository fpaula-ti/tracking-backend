package infrastructure

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// RouteMotorReaderPostgres implements domain.RouteMotorReader.
type RouteMotorReaderPostgres struct{ db *pgxpool.Pool }

// NewRouteMotorReader constructs the reader.
func NewRouteMotorReader(db *pgxpool.Pool) *RouteMotorReaderPostgres {
	return &RouteMotorReaderPostgres{db: db}
}

// CountActiveRoutesByCarrier counts non-archived routes for the carrier.
func (r *RouteMotorReaderPostgres) CountActiveRoutesByCarrier(ctx context.Context, tenantID, carrierID uuid.UUID) (int, error) {
	const q = `
		SELECT COUNT(*)::int FROM routes
		WHERE tenant_id = $1 AND carrier_id = $2 AND status <> 'archived'`
	var n int
	err := r.db.QueryRow(ctx, q, tenantID, carrierID).Scan(&n)
	return n, err
}

// ListRedistributeSlots returns routes with capacity headroom for redistribute.
func (r *RouteMotorReaderPostgres) ListRedistributeSlots(ctx context.Context, tenantID, carrierID uuid.UUID) ([]domain.MotorExistingRoute, error) {
	const q = `
		SELECT r.id, r.vehicle_id,
		       COALESCE(v.passenger_capacity, 0),
		       COALESCE(v.vehicle_category, ''),
		       (
		         SELECT COUNT(*)::int FROM passengers p
		         WHERE p.tenant_id = r.tenant_id AND p.route_id = r.id AND p.status = 'active'
		       ) AS occupied
		FROM routes r
		JOIN vehicles v ON v.tenant_id = r.tenant_id AND v.id = r.vehicle_id
		WHERE r.tenant_id = $1 AND r.carrier_id = $2 AND r.status <> 'archived'
		ORDER BY r.internal_code ASC`
	rows, err := r.db.Query(ctx, q, tenantID, carrierID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.MotorExistingRoute
	for rows.Next() {
		var slot domain.MotorExistingRoute
		if err := rows.Scan(&slot.RouteID, &slot.VehicleID, &slot.Capacity, &slot.VehicleCategory, &slot.Occupied); err != nil {
			return nil, err
		}
		out = append(out, slot)
	}
	return out, rows.Err()
}

var _ domain.RouteMotorReader = (*RouteMotorReaderPostgres)(nil)
