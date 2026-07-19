package infrastructure

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
)

// RouteKmReaderPostgres reads route real vs planned km from telemetry (RN-15.4).
type RouteKmReaderPostgres struct {
	pool *pgxpool.Pool
}

func NewRouteKmReader(pool *pgxpool.Pool) *RouteKmReaderPostgres {
	return &RouteKmReaderPostgres{pool: pool}
}

func (r *RouteKmReaderPostgres) ListRouteKmMetrics(
	ctx context.Context,
	tenantID uuid.UUID,
	from, until time.Time,
) ([]domain.RouteKmMetrics, error) {
	if r == nil || r.pool == nil {
		return nil, errors.New("nil route km reader")
	}
	rows, err := r.pool.Query(ctx, `
		SELECT
			r.id,
			r.vehicle_id,
			COALESCE(NULLIF(r.code, ''), NULLIF(r.internal_code, ''), r.name, ''),
			COALESCE(SUM(regm.useful_km), 0)::float8 AS real_km,
			COALESCE(MAX(r.estimated_distance_km), 0)::float8 AS planned_km,
			COALESCE(SUM(regm.useful_km), 0) < 10 AS low_reliability
		FROM routes r
		LEFT JOIN route_executions re
			ON re.route_id = r.id AND re.tenant_id = r.tenant_id
			AND re.started_at >= $2
			AND re.started_at < $3
			AND re.status IN ('completed', 'interrupted_contingency')
		LEFT JOIN route_execution_gps_metrics regm
			ON regm.route_execution_id = re.id AND regm.tenant_id = re.tenant_id
		WHERE r.tenant_id = $1
		GROUP BY r.id, r.vehicle_id, r.code, r.internal_code, r.name
		HAVING COALESCE(SUM(regm.useful_km), 0) > 0
	`, tenantID, from, until)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.RouteKmMetrics
	for rows.Next() {
		var m domain.RouteKmMetrics
		if err := rows.Scan(&m.RouteID, &m.VehicleID, &m.RouteCode, &m.RealKm, &m.PlannedKm, &m.LowReliability); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

var _ domain.RouteKmReader = (*RouteKmReaderPostgres)(nil)
