package infrastructure

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
)

// FuelEfficiencyReaderPostgres reads route km/L from fuel efficiency alerts (RN-15.3).
type FuelEfficiencyReaderPostgres struct {
	pool *pgxpool.Pool
}

func NewFuelEfficiencyReader(pool *pgxpool.Pool) *FuelEfficiencyReaderPostgres {
	return &FuelEfficiencyReaderPostgres{pool: pool}
}

func (r *FuelEfficiencyReaderPostgres) ListRouteKmPerLiter(
	ctx context.Context,
	tenantID uuid.UUID,
	from, until time.Time,
) ([]domain.RouteFuelMetrics, error) {
	if r == nil || r.pool == nil {
		return nil, errors.New("nil fuel efficiency reader")
	}
	rows, err := r.pool.Query(ctx, `
		SELECT
			r.id,
			r.vehicle_id,
			COALESCE(NULLIF(r.code, ''), NULLIF(r.internal_code, ''), r.name, ''),
			AVG(fea.km_per_liter)::float8 AS km_per_liter,
			COALESCE(km.useful_km, 0)::float8 AS useful_km,
			COALESCE(km.useful_km, 0) < 10 AS low_reliability
		FROM fuel_efficiency_alerts fea
		INNER JOIN routes r
			ON r.vehicle_id = fea.vehicle_id AND r.tenant_id = fea.tenant_id
		LEFT JOIN LATERAL (
			SELECT SUM(regm.useful_km) AS useful_km
			FROM route_executions re
			INNER JOIN route_execution_gps_metrics regm
				ON regm.route_execution_id = re.id AND regm.tenant_id = re.tenant_id
			WHERE re.tenant_id = r.tenant_id
			  AND re.route_id = r.id
			  AND re.started_at >= $2
			  AND re.started_at < $3
		) km ON true
		WHERE fea.tenant_id = $1
		  AND fea.created_at >= $2
		  AND fea.created_at < $3
		GROUP BY r.id, r.vehicle_id, r.code, r.internal_code, r.name, km.useful_km
	`, tenantID, from, until)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.RouteFuelMetrics
	for rows.Next() {
		var m domain.RouteFuelMetrics
		if err := rows.Scan(&m.RouteID, &m.VehicleID, &m.RouteCode, &m.KmPerLiter, &m.UsefulKm, &m.LowReliability); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

var _ domain.FuelEfficiencyReader = (*FuelEfficiencyReaderPostgres)(nil)
