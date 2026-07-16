package infrastructure

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	mdomain "github.com/FlavioVilaca/tracking/internal/monitoring/domain"
)

// PostgresLiveReader implements monitoring domain reads (no writes).
type PostgresLiveReader struct {
	db *pgxpool.Pool
}

// NewPostgresLiveReader constructs a Postgres reader.
func NewPostgresLiveReader(db *pgxpool.Pool) *PostgresLiveReader {
	return &PostgresLiveReader{db: db}
}

var _ mdomain.LiveReader = (*PostgresLiveReader)(nil)

func (p *PostgresLiveReader) GetTenantTimezone(ctx context.Context, tenantID uuid.UUID) (string, error) {
	const q = `SELECT COALESCE(NULLIF(trim(timezone), ''), 'UTC') FROM tenants WHERE id = $1`
	var tz string
	if err := p.db.QueryRow(ctx, q, tenantID).Scan(&tz); err != nil {
		return "", err
	}
	return tz, nil
}

func (p *PostgresLiveReader) GetDefaultArrivalBufferMin(ctx context.Context, tenantID uuid.UUID) (int32, error) {
	const q = `SELECT default_arrival_buffer_min FROM tenant_configs WHERE tenant_id = $1`
	var buf int32
	if err := p.db.QueryRow(ctx, q, tenantID).Scan(&buf); err != nil {
		return 0, err
	}
	return buf, nil
}

func (p *PostgresLiveReader) RouteExists(ctx context.Context, tenantID uuid.UUID, routeID uuid.UUID) (bool, error) {
	const q = `SELECT EXISTS(SELECT 1 FROM routes WHERE tenant_id=$1 AND id=$2)`
	var ok bool
	if err := p.db.QueryRow(ctx, q, tenantID, routeID).Scan(&ok); err != nil {
		return false, err
	}
	return ok, nil
}

const execJoinSelectBody = `
    re.id,
    re.route_id,
    re.direction::text,
    re.status::text,
    re.started_at,
    re.ended_at,
    re.effective_vehicle_id,
    COALESCE(r.name, '') AS route_name,
    COALESCE(r.code, '') AS route_code,
    r.encoded_polyline,
    (EXTRACT(HOUR FROM r.arrival_deadline))::integer,
    (EXTRACT(MINUTE FROM r.arrival_deadline))::integer,
    (EXTRACT(SECOND FROM r.arrival_deadline))::integer,
    v.license_plate,
    COALESCE((
      SELECT COUNT(DISTINCT ee.passenger_id)
      FROM execution_events ee
      WHERE ee.tenant_id = re.tenant_id
        AND ee.route_execution_id = re.id
        AND ee.event_type = 'passenger_boarded'
        AND ee.passenger_id IS NOT NULL
    ), 0) AS boarded_count,
    COALESCE((
      SELECT COUNT(DISTINCT ee.passenger_id)
      FROM execution_events ee
      WHERE ee.tenant_id = re.tenant_id
        AND ee.route_execution_id = re.id
        AND ee.event_type = 'passenger_absent'
        AND ee.passenger_id IS NOT NULL
    ), 0) AS absent_count,
    COALESCE((
      SELECT COUNT(*)
      FROM passengers p
      WHERE p.tenant_id = re.tenant_id
        AND p.route_id = re.route_id
        AND p.status = 'active'
    ), 0)::bigint AS passengers_on_route`

const listExecRowsSQLAllRoutes = `
SELECT ` + execJoinSelectBody + `
FROM route_executions re
INNER JOIN routes r ON r.id = re.route_id AND r.tenant_id = re.tenant_id
INNER JOIN vehicles v ON v.id = re.effective_vehicle_id AND v.tenant_id = re.tenant_id
WHERE re.tenant_id = $1
  AND re.operational_date = $2::date
ORDER BY COALESCE(re.started_at, re.created_at) NULLS LAST, r.code ASC, re.direction ASC
`

const listExecRowsSQLFilteredRoute = `
SELECT ` + execJoinSelectBody + `
FROM route_executions re
INNER JOIN routes r ON r.id = re.route_id AND r.tenant_id = re.tenant_id
INNER JOIN vehicles v ON v.id = re.effective_vehicle_id AND v.tenant_id = re.tenant_id
WHERE re.tenant_id = $1
  AND re.operational_date = $2::date
  AND re.route_id = $3
ORDER BY COALESCE(re.started_at, re.created_at) NULLS LAST, r.code ASC, re.direction ASC
`

// ListExecutionRows returns joins for executions on operational_date scoped by tenant (+ optional route filter).
func (p *PostgresLiveReader) ListExecutionRows(ctx context.Context, tenantID uuid.UUID, operationalDate time.Time, routeID *uuid.UUID) ([]mdomain.ExecutionRow, error) {
	dateStr := operationalDate.UTC().Format("2006-01-02")
	var rows pgx.Rows

	var err error

	if routeID != nil {
		rows, err = p.db.Query(ctx, listExecRowsSQLFilteredRoute, tenantID, dateStr, *routeID)
	} else {
		rows, err = p.db.Query(ctx, listExecRowsSQLAllRoutes, tenantID, dateStr)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []mdomain.ExecutionRow
	for rows.Next() {
		var r mdomain.ExecutionRow
		var enc pgtype.Text
		var sts pgtype.Timestamptz
		var ets pgtype.Timestamptz
		if err := rows.Scan(
			&r.RouteExecutionID,
			&r.RouteID,
			&r.Direction,
			&r.Status,
			&sts,
			&ets,
			&r.VehicleID,
			&r.RouteName,
			&r.RouteCode,
			&enc,
			&r.HourDeadline,
			&r.MinDeadline,
			&r.SecDeadline,
			&r.VehicleLabel,
			&r.BoardedCount,
			&r.AbsentCount,
			&r.PassengersOnRoute,
		); err != nil {
			return nil, err
		}
		if enc.Valid && enc.String != "" {
			s := enc.String
			r.EncodedPolyline = &s
		}
		if sts.Valid {
			t := sts.Time.UTC()
			r.StartedAt = &t
		}
		if ets.Valid {
			t := ets.Time.UTC()
			r.EndedAt = &t
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

const execBoardSQL = `
SELECT
    re.id AS route_execution_id,
    pp.id AS pickup_point_id,
    pp.sequence_order,
    COALESCE((
      SELECT COUNT(DISTINCT ee.passenger_id)
      FROM execution_events ee
      WHERE ee.tenant_id = $1
        AND ee.route_execution_id = re.id
        AND ee.pickup_point_id = pp.id
        AND ee.event_type = 'passenger_boarded'
        AND ee.passenger_id IS NOT NULL
    ), 0) AS boarded_count,
    COALESCE((
      SELECT COUNT(DISTINCT ee.passenger_id)
      FROM execution_events ee
      WHERE ee.tenant_id = $1
        AND ee.route_execution_id = re.id
        AND ee.pickup_point_id = pp.id
        AND ee.event_type = 'passenger_absent'
        AND ee.passenger_id IS NOT NULL
    ), 0) AS absent_count,
    COALESCE((
      SELECT COUNT(*)
      FROM passengers p
      WHERE p.tenant_id = $1
        AND p.pickup_point_id = pp.id
        AND p.status = 'active'
    ), 0)::bigint AS passengers_at_stop
FROM route_executions re
INNER JOIN pickup_points pp ON pp.route_id = re.route_id
  AND pp.tenant_id = re.tenant_id
WHERE re.tenant_id = $1
  AND re.route_id = $2
  AND re.operational_date = $3::date
ORDER BY re.id, pp.sequence_order
`

func (p *PostgresLiveReader) ListExecutionBoardRows(ctx context.Context, tenantID uuid.UUID, routeID uuid.UUID, operationalDate time.Time) ([]mdomain.RouteBoardRow, error) {
	dateStr := operationalDate.UTC().Format("2006-01-02")
	rows, err := p.db.Query(ctx, execBoardSQL, tenantID, routeID, dateStr)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []mdomain.RouteBoardRow
	for rows.Next() {
		var r mdomain.RouteBoardRow
		if err := rows.Scan(&r.RouteExecutionID, &r.PickupPointID, &r.SequenceOrder, &r.BoardedCount, &r.AbsentCount, &r.PassengersAtStop); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
