package infrastructure

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/telemetryarchive/domain"
)

// PostgresTrailReader reads vehicle_telemetry_points for archival.
type PostgresTrailReader struct {
	Pool *pgxpool.Pool
}

func NewPostgresTrailReader(pool *pgxpool.Pool) *PostgresTrailReader {
	return &PostgresTrailReader{Pool: pool}
}

var _ domain.TrailReader = (*PostgresTrailReader)(nil)

func (r *PostgresTrailReader) ListEligibleDays(ctx context.Context, cutoff time.Time, tenantFilter *uuid.UUID) ([]domain.EligibleDay, error) {
	if r == nil || r.Pool == nil {
		return nil, fmt.Errorf("postgres trail reader not configured")
	}
	cutoff = cutoff.UTC()

	if tenantFilter != nil {
		pgRows, qErr := r.Pool.Query(ctx, `
SELECT t.tenant_id, t.day
FROM (
  SELECT tenant_id, date_trunc('day', recorded_at AT TIME ZONE 'UTC')::date AS day
  FROM vehicle_telemetry_points
  WHERE recorded_at < $1 AND tenant_id = $2
  GROUP BY tenant_id, day
) t
WHERE NOT EXISTS (
  SELECT 1
  FROM route_executions re
  LEFT JOIN route_execution_gps_metrics m
    ON m.route_execution_id = re.id AND m.tenant_id = re.tenant_id
  WHERE re.tenant_id = t.tenant_id
    AND re.operational_date = t.day
    AND re.status IN ('completed', 'interrupted_contingency')
    AND (m.finalized_at IS NULL)
)
AND NOT EXISTS (
  SELECT 1
  FROM driver_journeys dj
  LEFT JOIN journey_vehicle_gps_metrics jvm
    ON jvm.journey_id = dj.id AND jvm.tenant_id = dj.tenant_id
  WHERE dj.tenant_id = t.tenant_id
    AND dj.operational_date = t.day
    AND dj.status = 'closed'
    AND (jvm.finalized_at IS NULL)
)
ORDER BY t.day ASC, t.tenant_id ASC`, cutoff, *tenantFilter)
		if qErr != nil {
			return nil, fmt.Errorf("list eligible days: %w", qErr)
		}
		defer pgRows.Close()
		return scanEligibleDays(pgRows)
	}

	pgRows, err := r.Pool.Query(ctx, `
SELECT t.tenant_id, t.day
FROM (
  SELECT tenant_id, date_trunc('day', recorded_at AT TIME ZONE 'UTC')::date AS day
  FROM vehicle_telemetry_points
  WHERE recorded_at < $1
  GROUP BY tenant_id, day
) t
WHERE NOT EXISTS (
  SELECT 1
  FROM route_executions re
  LEFT JOIN route_execution_gps_metrics m
    ON m.route_execution_id = re.id AND m.tenant_id = re.tenant_id
  WHERE re.tenant_id = t.tenant_id
    AND re.operational_date = t.day
    AND re.status IN ('completed', 'interrupted_contingency')
    AND (m.finalized_at IS NULL)
)
AND NOT EXISTS (
  SELECT 1
  FROM driver_journeys dj
  LEFT JOIN journey_vehicle_gps_metrics jvm
    ON jvm.journey_id = dj.id AND jvm.tenant_id = dj.tenant_id
  WHERE dj.tenant_id = t.tenant_id
    AND dj.operational_date = t.day
    AND dj.status = 'closed'
    AND (jvm.finalized_at IS NULL)
)
ORDER BY t.day ASC, t.tenant_id ASC`, cutoff)
	if err != nil {
		return nil, fmt.Errorf("list eligible days: %w", err)
	}
	defer pgRows.Close()
	return scanEligibleDays(pgRows)
}

type rowScanner interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}

func scanEligibleDays(rows rowScanner) ([]domain.EligibleDay, error) {
	out := make([]domain.EligibleDay, 0)
	for rows.Next() {
		var tenantID uuid.UUID
		var day time.Time
		if err := rows.Scan(&tenantID, &day); err != nil {
			return nil, err
		}
		dayUTC := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
		out = append(out, domain.EligibleDay{TenantID: tenantID, Day: dayUTC})
	}
	return out, rows.Err()
}

func (r *PostgresTrailReader) FetchAllDayRows(ctx context.Context, tenantID uuid.UUID, dayStart time.Time) ([]domain.ArchiveRow, error) {
	if r == nil || r.Pool == nil {
		return nil, fmt.Errorf("postgres trail reader not configured")
	}
	dayStart = dayStart.UTC()
	dayEnd := dayStart.AddDate(0, 0, 1)

	rows, err := r.Pool.Query(ctx, `
SELECT id, tenant_id, vehicle_id, journey_id, route_execution_id,
       recorded_at, received_at, lat, lng, accuracy_m, speed_kmh, heading
FROM vehicle_telemetry_points
WHERE tenant_id = $1
  AND recorded_at >= $2
  AND recorded_at < $3
ORDER BY recorded_at ASC, vehicle_id ASC, id ASC`, tenantID, dayStart, dayEnd)
	if err != nil {
		return nil, fmt.Errorf("fetch day rows: %w", err)
	}
	defer rows.Close()

	out := make([]domain.ArchiveRow, 0)
	for rows.Next() {
		var row domain.ArchiveRow
		if err := rows.Scan(
			&row.ID, &row.TenantID, &row.VehicleID, &row.JourneyID, &row.RouteExecutionID,
			&row.RecordedAt, &row.ReceivedAt, &row.Lat, &row.Lng, &row.AccuracyM, &row.SpeedKmh, &row.Heading,
		); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *PostgresTrailReader) CountDayRows(ctx context.Context, tenantID uuid.UUID, dayStart time.Time) (int64, error) {
	if r == nil || r.Pool == nil {
		return 0, fmt.Errorf("postgres trail reader not configured")
	}
	dayStart = dayStart.UTC()
	dayEnd := dayStart.AddDate(0, 0, 1)
	var n int64
	err := r.Pool.QueryRow(ctx, `
SELECT COUNT(*) FROM vehicle_telemetry_points
WHERE tenant_id = $1 AND recorded_at >= $2 AND recorded_at < $3`,
		tenantID, dayStart, dayEnd).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count day rows: %w", err)
	}
	return n, nil
}
