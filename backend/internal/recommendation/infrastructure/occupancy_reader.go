package infrastructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
)

// OccupancyReaderPostgres reads current active passenger counts per published route (D2).
type OccupancyReaderPostgres struct {
	pool *pgxpool.Pool
}

func NewOccupancyReader(pool *pgxpool.Pool) *OccupancyReaderPostgres {
	return &OccupancyReaderPostgres{pool: pool}
}

func (r *OccupancyReaderPostgres) GetActiveRouteOccupancy(ctx context.Context, tenantID uuid.UUID) ([]domain.RouteOccupancy, error) {
	if r == nil || r.pool == nil {
		return nil, errors.New("nil occupancy reader")
	}
	rows, err := r.pool.Query(ctx, `
		SELECT
			r.id,
			r.vehicle_id,
			r.client_id,
			COALESCE(r.code, r.internal_code, ''),
			COUNT(p.id) FILTER (WHERE p.status = 'active')::int,
			v.passenger_capacity
		FROM routes r
		INNER JOIN vehicles v ON v.id = r.vehicle_id AND v.tenant_id = r.tenant_id
		LEFT JOIN passengers p ON p.tenant_id = r.tenant_id
			AND p.status = 'active'
			AND COALESCE(p.route_id, (
				SELECT pp.route_id FROM pickup_points pp
				WHERE pp.id = p.pickup_point_id AND pp.tenant_id = p.tenant_id
			)) = r.id
		WHERE r.tenant_id = $1
		  AND r.status = 'published'
		  AND r.operational_status = 'active'
		GROUP BY r.id, r.vehicle_id, r.client_id, r.code, r.internal_code, v.passenger_capacity
	`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.RouteOccupancy
	for rows.Next() {
		var o domain.RouteOccupancy
		if err := rows.Scan(&o.RouteID, &o.VehicleID, &o.ClientID, &o.RouteCode, &o.ActivePassengers, &o.VehicleCapacity); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

var _ domain.OccupancyReader = (*OccupancyReaderPostgres)(nil)
