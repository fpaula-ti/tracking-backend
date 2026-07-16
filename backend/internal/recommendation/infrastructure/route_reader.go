package infrastructure

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
)

// RouteReaderPostgres loads published routes with pickup coordinates (geo_overlap, D7).
type RouteReaderPostgres struct {
	pool *pgxpool.Pool
}

func NewRouteReader(pool *pgxpool.Pool) *RouteReaderPostgres {
	return &RouteReaderPostgres{pool: pool}
}

func (r *RouteReaderPostgres) GetActiveRoutesWithPickups(ctx context.Context, tenantID uuid.UUID) ([]domain.RouteWithPickups, error) {
	if r == nil || r.pool == nil {
		return nil, errors.New("nil route reader")
	}
	rows, err := r.pool.Query(ctx, `
		SELECT
			r.id,
			r.vehicle_id,
			r.client_id,
			COALESCE(r.code, r.internal_code, ''),
			r.arrival_deadline
		FROM routes r
		WHERE r.tenant_id = $1
		  AND r.status = 'published'
		  AND r.operational_status = 'active'
	`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type routeRow struct {
		id       uuid.UUID
		vehicle  uuid.UUID
		client   uuid.UUID
		code     string
		deadline time.Time
	}
	var routeRows []routeRow
	for rows.Next() {
		var rr routeRow
		if err := rows.Scan(&rr.id, &rr.vehicle, &rr.client, &rr.code, &rr.deadline); err != nil {
			return nil, err
		}
		routeRows = append(routeRows, rr)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]domain.RouteWithPickups, 0, len(routeRows))
	for _, rr := range routeRows {
		pickups, err := r.loadPickups(ctx, tenantID, rr.id)
		if err != nil {
			return nil, err
		}
		if len(pickups) == 0 {
			continue
		}
		out = append(out, domain.RouteWithPickups{
			RouteID:         rr.id,
			VehicleID:       rr.vehicle,
			ClientID:        rr.client,
			RouteCode:       rr.code,
			ArrivalDeadline: rr.deadline,
			Pickups:         pickups,
		})
	}
	return out, nil
}

func (r *RouteReaderPostgres) loadPickups(ctx context.Context, tenantID, routeID uuid.UUID) ([]domain.LatLng, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT pp.lat, pp.lng
		FROM pickup_points pp
		WHERE pp.tenant_id = $1 AND pp.route_id = $2
		  AND pp.lat IS NOT NULL AND pp.lng IS NOT NULL
		ORDER BY pp.sequence_order
	`, tenantID, routeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.LatLng
	for rows.Next() {
		var p domain.LatLng
		if err := rows.Scan(&p.Lat, &p.Lng); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

var _ domain.RouteReader = (*RouteReaderPostgres)(nil)
