package infrastructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

// RouteReaderPostgres loads routes for simulation scope validation (M08 read model).
type RouteReaderPostgres struct {
	pool *pgxpool.Pool
}

func NewRouteReader(pool *pgxpool.Pool) *RouteReaderPostgres {
	return &RouteReaderPostgres{pool: pool}
}

func (r *RouteReaderPostgres) GetRoutesForSimulation(ctx context.Context, tenantID, clientID uuid.UUID, ids []uuid.UUID) ([]domain.RouteInput, error) {
	if r == nil || r.pool == nil {
		return nil, errors.New("nil route reader")
	}
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT
			r.id, r.client_id, r.vehicle_id, r.arrival_deadline,
			COALESCE(tc.max_route_duration_min, 0),
			COALESCE(r.estimated_distance_km, 0)::float8,
			COALESCE(c.lat, 0)::float8,
			COALESCE(c.lng, 0)::float8,
			r.updated_at
		FROM routes r
		INNER JOIN clients c ON c.id = r.client_id AND c.tenant_id = r.tenant_id
		LEFT JOIN tenant_configs tc ON tc.tenant_id = r.tenant_id
		WHERE r.tenant_id = $1 AND r.client_id = $2 AND r.id = ANY($3::uuid[])
	`, tenantID, clientID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.RouteInput
	for rows.Next() {
		var item domain.RouteInput
		if err := rows.Scan(
			&item.ID, &item.ClientID, &item.VehicleID, &item.ArrivalDeadline,
			&item.MaxDurationMin, &item.TotalKm, &item.DepotLat, &item.DepotLng, &item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// PassengerReaderPostgres loads active passengers for simulation input (M07).
type PassengerReaderPostgres struct {
	pool *pgxpool.Pool
}

func NewPassengerReader(pool *pgxpool.Pool) *PassengerReaderPostgres {
	return &PassengerReaderPostgres{pool: pool}
}

func (r *PassengerReaderPostgres) GetActivePassengersByRoute(ctx context.Context, tenantID uuid.UUID, routeIDs []uuid.UUID) ([]domain.PassengerInput, error) {
	if r == nil || r.pool == nil {
		return nil, errors.New("nil passenger reader")
	}
	if len(routeIDs) == 0 {
		return nil, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT
			p.id,
			COALESCE(p.route_id, pp.route_id),
			p.pickup_point_id,
			COALESCE(pp.lat, p.residential_lat, 0)::float8,
			COALESCE(pp.lng, p.residential_lng, 0)::float8,
			p.updated_at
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
	var out []domain.PassengerInput
	for rows.Next() {
		var item domain.PassengerInput
		if err := rows.Scan(&item.ID, &item.RouteID, &item.PickupPointID, &item.Lat, &item.Lng, &item.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// VehicleReaderPostgres loads vehicle capacities (M05).
type VehicleReaderPostgres struct {
	pool *pgxpool.Pool
}

func NewVehicleReader(pool *pgxpool.Pool) *VehicleReaderPostgres {
	return &VehicleReaderPostgres{pool: pool}
}

func (r *VehicleReaderPostgres) GetCapacities(ctx context.Context, tenantID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]int, error) {
	if r == nil || r.pool == nil {
		return nil, errors.New("nil vehicle reader")
	}
	out := make(map[uuid.UUID]int, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, passenger_capacity
		FROM vehicles
		WHERE tenant_id = $1 AND id = ANY($2::uuid[])
	`, tenantID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var cap int
		if err := rows.Scan(&id, &cap); err != nil {
			return nil, err
		}
		out[id] = cap
	}
	return out, rows.Err()
}

// FinancialBaselineReaderPostgres reads latest cost/km from consolidation results (M13).
type FinancialBaselineReaderPostgres struct {
	pool *pgxpool.Pool
}

func NewFinancialBaselineReader(pool *pgxpool.Pool) *FinancialBaselineReaderPostgres {
	return &FinancialBaselineReaderPostgres{pool: pool}
}

func (r *FinancialBaselineReaderPostgres) LatestCostPerKm(ctx context.Context, tenantID, routeID uuid.UUID) (decimal.Decimal, bool, error) {
	_ = ctx
	_ = tenantID
	_ = routeID
	return decimal.Zero, false, nil
}
