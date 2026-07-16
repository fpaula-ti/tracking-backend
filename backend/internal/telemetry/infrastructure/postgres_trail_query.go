package infrastructure

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	tdomain "github.com/FlavioVilaca/tracking/internal/telemetry/domain"
)

// PostgresTrailQueryReader reads vehicle_telemetry_points for km computation.
type PostgresTrailQueryReader struct {
	Pool *pgxpool.Pool
}

func NewPostgresTrailQueryReader(pool *pgxpool.Pool) *PostgresTrailQueryReader {
	return &PostgresTrailQueryReader{Pool: pool}
}

var _ tdomain.TrailQueryReader = (*PostgresTrailQueryReader)(nil)

func (r *PostgresTrailQueryReader) ListTrailPoints(
	ctx context.Context,
	tenantID, vehicleID uuid.UUID,
	from, to time.Time,
) ([]tdomain.TrailPoint, error) {
	if r == nil || r.Pool == nil {
		return nil, fmt.Errorf("postgres trail query reader not configured")
	}
	rows, err := r.Pool.Query(ctx, `
SELECT lat, lng, recorded_at, accuracy_m
FROM vehicle_telemetry_points
WHERE tenant_id = $1
  AND vehicle_id = $2
  AND recorded_at >= $3
  AND recorded_at <= $4
ORDER BY recorded_at ASC`, tenantID, vehicleID, from.UTC(), to.UTC())
	if err != nil {
		return nil, fmt.Errorf("list trail points: %w", err)
	}
	defer rows.Close()

	out := make([]tdomain.TrailPoint, 0)
	for rows.Next() {
		var p tdomain.TrailPoint
		if err := rows.Scan(&p.Lat, &p.Lng, &p.RecordedAt, &p.AccuracyM); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PostgresExecutionContextAdapter reads execution windows from route_executions (M09 data).
type PostgresExecutionContextAdapter struct {
	Pool *pgxpool.Pool
}

func NewPostgresExecutionContextAdapter(pool *pgxpool.Pool) *PostgresExecutionContextAdapter {
	return &PostgresExecutionContextAdapter{Pool: pool}
}

var _ tdomain.ExecutionContextReader = (*PostgresExecutionContextAdapter)(nil)

func (a *PostgresExecutionContextAdapter) GetExecutionTrailWindow(
	ctx context.Context,
	tenantID, routeExecutionID uuid.UUID,
) (*tdomain.ExecutionTrailWindow, error) {
	if a == nil || a.Pool == nil {
		return nil, fmt.Errorf("execution context adapter not configured")
	}
	var w tdomain.ExecutionTrailWindow
	var startedAt, endedAt time.Time
	var estKm *float64
	err := a.Pool.QueryRow(ctx, `
SELECT re.id, re.tenant_id, re.journey_id, re.effective_vehicle_id, re.status,
       re.started_at, re.ended_at, r.estimated_distance_km
FROM route_executions re
INNER JOIN routes r ON r.id = re.route_id AND r.tenant_id = re.tenant_id
WHERE re.tenant_id = $1 AND re.id = $2`, tenantID, routeExecutionID).Scan(
		&w.RouteExecutionID, &w.TenantID, &w.JourneyID, &w.VehicleID, &w.Status,
		&startedAt, &endedAt, &estKm,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("route execution not found")
		}
		return nil, fmt.Errorf("get execution trail window: %w", err)
	}
	if startedAt.IsZero() || endedAt.IsZero() {
		return nil, fmt.Errorf("execution missing started_at or ended_at")
	}
	w.StartedAt = startedAt.UTC()
	w.EndedAt = endedAt.UTC()
	w.EstimatedKm = estKm
	return &w, nil
}

func (a *PostgresExecutionContextAdapter) ListExecutionTrailWindowsForJourney(
	ctx context.Context,
	tenantID, journeyID uuid.UUID,
) ([]tdomain.ExecutionTrailWindow, error) {
	if a == nil || a.Pool == nil {
		return nil, fmt.Errorf("execution context adapter not configured")
	}
	rows, err := a.Pool.Query(ctx, `
SELECT re.id, re.tenant_id, re.journey_id, re.effective_vehicle_id, re.status,
       re.started_at, re.ended_at, r.estimated_distance_km
FROM route_executions re
INNER JOIN routes r ON r.id = re.route_id AND r.tenant_id = re.tenant_id
WHERE re.tenant_id = $1 AND re.journey_id = $2
  AND re.status IN ('completed', 'interrupted_contingency')
  AND re.started_at IS NOT NULL AND re.ended_at IS NOT NULL
ORDER BY re.started_at ASC`, tenantID, journeyID)
	if err != nil {
		return nil, fmt.Errorf("list execution windows: %w", err)
	}
	defer rows.Close()
	out := make([]tdomain.ExecutionTrailWindow, 0)
	for rows.Next() {
		var w tdomain.ExecutionTrailWindow
		var startedAt, endedAt time.Time
		var estKm *float64
		if err := rows.Scan(
			&w.RouteExecutionID, &w.TenantID, &w.JourneyID, &w.VehicleID, &w.Status,
			&startedAt, &endedAt, &estKm,
		); err != nil {
			return nil, err
		}
		w.StartedAt = startedAt.UTC()
		w.EndedAt = endedAt.UTC()
		w.EstimatedKm = estKm
		out = append(out, w)
	}
	return out, rows.Err()
}

func (a *PostgresExecutionContextAdapter) GetJourneyTrailWindow(
	ctx context.Context,
	tenantID, journeyID uuid.UUID,
) (*tdomain.JourneyTrailWindow, error) {
	if a == nil || a.Pool == nil {
		return nil, fmt.Errorf("execution context adapter not configured")
	}
	var w tdomain.JourneyTrailWindow
	var startedAt time.Time
	var endedAt *time.Time
	err := a.Pool.QueryRow(ctx, `
SELECT tenant_id, id, started_at, ended_at
FROM driver_journeys
WHERE tenant_id = $1 AND id = $2`, tenantID, journeyID).Scan(
		&w.TenantID, &w.JourneyID, &startedAt, &endedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("journey not found")
		}
		return nil, fmt.Errorf("get journey window: %w", err)
	}
	if endedAt == nil || endedAt.IsZero() {
		return nil, fmt.Errorf("journey not closed")
	}
	w.StartedAt = startedAt.UTC()
	w.EndedAt = endedAt.UTC()
	return &w, nil
}
