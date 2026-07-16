package infrastructure

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	tdomain "github.com/FlavioVilaca/tracking/internal/telemetry/domain"
)

// PostgresGpsMetricsStore persists route_execution_gps_metrics rows.
type PostgresGpsMetricsStore struct {
	Pool *pgxpool.Pool
}

func NewPostgresGpsMetricsStore(pool *pgxpool.Pool) *PostgresGpsMetricsStore {
	return &PostgresGpsMetricsStore{Pool: pool}
}

var _ tdomain.RouteExecutionGpsMetricsStore = (*PostgresGpsMetricsStore)(nil)

func (s *PostgresGpsMetricsStore) UpsertRouteExecutionMetrics(ctx context.Context, m tdomain.RouteExecutionGpsMetrics) error {
	if s == nil || s.Pool == nil {
		return fmt.Errorf("gps metrics store not configured")
	}
	var useful *float64
	if m.UsefulKm != nil {
		v := *m.UsefulKm
		useful = &v
	}
	_, err := s.Pool.Exec(ctx, `
INSERT INTO route_execution_gps_metrics (
    route_execution_id, tenant_id, useful_km, useful_km_estimated,
    point_count, quality, algorithm_version, computed_at, finalized_at, updated_at
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9, now())
ON CONFLICT (route_execution_id) DO UPDATE SET
    useful_km = EXCLUDED.useful_km,
    useful_km_estimated = EXCLUDED.useful_km_estimated,
    point_count = EXCLUDED.point_count,
    quality = EXCLUDED.quality,
    algorithm_version = EXCLUDED.algorithm_version,
    computed_at = EXCLUDED.computed_at,
    finalized_at = COALESCE(route_execution_gps_metrics.finalized_at, EXCLUDED.finalized_at),
    updated_at = now()`,
		m.RouteExecutionID, m.TenantID, useful, m.UsefulKmEstimated,
		m.PointCount, string(m.Quality), m.AlgorithmVersion, m.ComputedAt, m.FinalizedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert route_execution_gps_metrics: %w", err)
	}
	return nil
}

func (s *PostgresGpsMetricsStore) GetRouteExecutionMetrics(
	ctx context.Context,
	tenantID, routeExecutionID uuid.UUID,
) (*tdomain.RouteExecutionGpsMetrics, error) {
	if s == nil || s.Pool == nil {
		return nil, fmt.Errorf("gps metrics store not configured")
	}
	var m tdomain.RouteExecutionGpsMetrics
	var quality string
	var usefulStr *string
	err := s.Pool.QueryRow(ctx, `
SELECT route_execution_id, tenant_id, useful_km::text, useful_km_estimated,
       point_count, quality, algorithm_version, computed_at, finalized_at
FROM route_execution_gps_metrics
WHERE tenant_id = $1 AND route_execution_id = $2`, tenantID, routeExecutionID).Scan(
		&m.RouteExecutionID, &m.TenantID, &usefulStr, &m.UsefulKmEstimated,
		&m.PointCount, &quality, &m.AlgorithmVersion, &m.ComputedAt, &m.FinalizedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("get route_execution_gps_metrics: %w", err)
	}
	if usefulStr != nil {
		var v float64
		if _, scanErr := fmt.Sscanf(*usefulStr, "%f", &v); scanErr == nil {
			m.UsefulKm = &v
		}
	}
	m.Quality = tdomain.GpsQuality(quality)
	return &m, nil
}

func (s *PostgresGpsMetricsStore) FinalizeRouteExecutionMetrics(ctx context.Context, tenantID, routeExecutionID uuid.UUID, at time.Time) error {
	if s == nil || s.Pool == nil {
		return fmt.Errorf("gps metrics store not configured")
	}
	_, err := s.Pool.Exec(ctx, `
UPDATE route_execution_gps_metrics
SET finalized_at = $3, updated_at = now()
WHERE tenant_id = $1 AND route_execution_id = $2 AND finalized_at IS NULL`,
		tenantID, routeExecutionID, at.UTC())
	return err
}

func (s *PostgresGpsMetricsStore) UpsertJourneyVehicleMetrics(ctx context.Context, m tdomain.JourneyVehicleGpsMetrics) error {
	if s == nil || s.Pool == nil {
		return fmt.Errorf("gps metrics store not configured")
	}
	id := m.ID
	if id == uuid.Nil {
		id = uuid.New()
	}
	_, err := s.Pool.Exec(ctx, `
INSERT INTO journey_vehicle_gps_metrics (
    id, tenant_id, journey_id, vehicle_id, useful_km, dead_km,
    point_count, quality, algorithm_version, computed_at, finalized_at, updated_at
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11, now())
ON CONFLICT (tenant_id, journey_id, vehicle_id) DO UPDATE SET
    useful_km = EXCLUDED.useful_km,
    dead_km = EXCLUDED.dead_km,
    point_count = EXCLUDED.point_count,
    quality = EXCLUDED.quality,
    algorithm_version = EXCLUDED.algorithm_version,
    computed_at = EXCLUDED.computed_at,
    finalized_at = EXCLUDED.finalized_at,
    updated_at = now()`,
		id, m.TenantID, m.JourneyID, m.VehicleID, m.UsefulKm, m.DeadKm,
		m.PointCount, string(m.Quality), m.AlgorithmVersion, m.ComputedAt, m.FinalizedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert journey_vehicle_gps_metrics: %w", err)
	}
	return nil
}
