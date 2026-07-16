package infrastructure

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	platdb "github.com/FlavioVilaca/tracking/internal/platform/database"
	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

const pgUniqueViolation = "23505"
const (
	pgConstraintJourneyDriverDate = "uq_driver_journeys_tenant_driver_date"
	pgConstraintClientEvent       = "uq_execution_events_client_event"
	pgConstraintBoardingOnce      = "uq_execution_events_boarding_once"
)

func dbExec(ctx context.Context, pool *pgxpool.Pool) platdb.DBTX {
	return platdb.Executor(ctx, pool)
}

// Postgres persists module 09 tables (journeys, route_executions, execution_events).
type Postgres struct {
	pool *pgxpool.Pool
}

// NewPostgres wires a PostgreSQL-backed repository.
func NewPostgres(pool *pgxpool.Pool) *Postgres {
	return &Postgres{pool: pool}
}

var (
	_ rexecd.JourneyRepository        = (*Postgres)(nil)
	_ rexecd.RouteExecutionRepository = (*Postgres)(nil)
	_ rexecd.ExecutionEventRepository = (*Postgres)(nil)
)

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation
}

func uniqueViolationConstraint(err error) string {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != pgUniqueViolation {
		return ""
	}
	return pgErr.ConstraintName
}

func itoa(v int) string { return strconv.FormatInt(int64(v), 10) }

func formatOperationalDateUTC(t time.Time) string {
	return t.UTC().Format("2006-01-02")
}

// ─── Journeys ───────────────────────────────────────────────────────────────

func (p *Postgres) InsertJourney(ctx context.Context, j *rexecd.DriverJourney) error {
	const q = `
		INSERT INTO driver_journeys (
			id, tenant_id, driver_id, operational_date, status, started_at,
			start_lat, start_lng, created_at, updated_at
		) VALUES ($1,$2,$3,$4::date,$5,$6,$7,$8, now(), now())
		RETURNING created_at, updated_at`
	err := dbExec(ctx, p.pool).QueryRow(ctx, q,
		j.ID, j.TenantID, j.DriverID, formatOperationalDateUTC(j.OperationalDate), string(j.Status), j.StartedAt,
		j.StartLat, j.StartLng,
	).Scan(&j.CreatedAt, &j.UpdatedAt)
	if uniqueViolationConstraint(err) == pgConstraintJourneyDriverDate {
		return rexecd.JourneyAlreadyActiveError()
	}
	return err
}

func (p *Postgres) GetJourneyByID(ctx context.Context, tenantID, journeyID uuid.UUID) (*rexecd.DriverJourney, error) {
	const q = `
		SELECT id, tenant_id, driver_id, operational_date, status,
		       started_at, start_lat, start_lng, ended_at, end_lat, end_lng, created_at, updated_at
		FROM driver_journeys WHERE tenant_id=$1 AND id=$2`
	j, err := scanJourney(dbExec(ctx, p.pool).QueryRow(ctx, q, tenantID, journeyID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return j, err
}

func (p *Postgres) GetActiveForDriver(ctx context.Context, tenantID, driverID uuid.UUID) (*rexecd.DriverJourney, error) {
	const q = `
		SELECT id, tenant_id, driver_id, operational_date, status,
		       started_at, start_lat, start_lng, ended_at, end_lat, end_lng, created_at, updated_at
		FROM driver_journeys
		WHERE tenant_id=$1 AND driver_id=$2 AND status='active'
		LIMIT 1`
	j, err := scanJourney(dbExec(ctx, p.pool).QueryRow(ctx, q, tenantID, driverID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return j, err
}

func (p *Postgres) GetByDriverAndDate(ctx context.Context, tenantID, driverID uuid.UUID, operationalDate time.Time) (*rexecd.DriverJourney, error) {
	const q = `
		SELECT id, tenant_id, driver_id, operational_date, status,
		       started_at, start_lat, start_lng, ended_at, end_lat, end_lng, created_at, updated_at
		FROM driver_journeys
		WHERE tenant_id=$1 AND driver_id=$2 AND operational_date=$3::date
		LIMIT 1`
	j, err := scanJourney(dbExec(ctx, p.pool).QueryRow(ctx, q, tenantID, driverID, formatOperationalDateUTC(operationalDate)))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return j, err
}

func (p *Postgres) Close(ctx context.Context, tenantID uuid.UUID, id uuid.UUID, endedAt time.Time, endLat, endLng *float64) (*rexecd.DriverJourney, error) {
	const q = `
		UPDATE driver_journeys
		SET status='closed', ended_at=$3, end_lat=$4, end_lng=$5, updated_at=now()
		WHERE tenant_id=$1 AND id=$2 AND status='active'
		RETURNING id, tenant_id, driver_id, operational_date, status,
			started_at, start_lat, start_lng, ended_at, end_lat, end_lng, created_at, updated_at`
	return scanJourney(dbExec(ctx, p.pool).QueryRow(ctx, q, tenantID, id, endedAt, endLat, endLng))
}

func (p *Postgres) HasInProgressExecutions(ctx context.Context, tenantID, journeyID uuid.UUID) (bool, error) {
	const q = `
		SELECT EXISTS(
			SELECT 1 FROM route_executions
			WHERE tenant_id=$1 AND journey_id=$2 AND status='in_progress'
		)`
	var ok bool
	err := dbExec(ctx, p.pool).QueryRow(ctx, q, tenantID, journeyID).Scan(&ok)
	return ok, err
}

// ─── Route executions ─────────────────────────────────────────────────────────

func scanExecution(rows pgx.Row, x *rexecd.RouteExecution) error {
	var (
		started sql.NullTime
		ended   sql.NullTime
		ver     sql.NullInt32
		cont    sql.NullString
		dir     string
		st      string
		opDate  time.Time
	)

	err := rows.Scan(
		&x.ID, &x.TenantID, &x.JourneyID, &x.RouteID, &opDate, &dir,
		&x.EffectiveVehicleID, &x.EffectiveDriverID, &st,
		&started, &ended, &ver, &cont,
		&x.CreatedAt, &x.UpdatedAt,
	)
	if err != nil {
		return err
	}
	x.Direction = rexecd.RouteExecutionDirection(dir)
	x.Status = rexecd.RouteExecutionStatus(st)
	x.OperationalDate = opDate.UTC().Truncate(24 * time.Hour)
	if started.Valid {
		t := started.Time
		x.StartedAt = &t
	}
	if ended.Valid {
		t := ended.Time
		x.EndedAt = &t
	}
	if ver.Valid {
		v := int(ver.Int32)
		x.RoutePublishedVersion = &v
	}
	if cont.Valid {
		id, ierr := uuid.Parse(cont.String)
		if ierr != nil {
			return ierr
		}
		x.ContingenciaRef = &id
	}
	return nil
}

func (p *Postgres) InsertExecution(ctx context.Context, x *rexecd.RouteExecution) error {
	const q = `
		INSERT INTO route_executions (
			id, tenant_id, journey_id, route_id, operational_date, direction,
			effective_vehicle_id, effective_driver_id, status,
			started_at, ended_at, route_published_version, contingencia_ref, created_at, updated_at
		) VALUES (
			$1,$2,$3,$4,$5::date,$6,$7,$8,$9,$10,$11,$12,$13, now(), now()
		) RETURNING id, tenant_id, journey_id, route_id, operational_date, direction,
			effective_vehicle_id, effective_driver_id, status,
			started_at, ended_at, route_published_version, contingencia_ref::text AS contingencia_ref, created_at, updated_at`
	return scanExecution(dbExec(ctx, p.pool).QueryRow(ctx, q,
		x.ID, x.TenantID, x.JourneyID, x.RouteID, formatOperationalDateUTC(x.OperationalDate), string(x.Direction),
		x.EffectiveVehicleID, x.EffectiveDriverID, string(x.Status),
		x.StartedAt, x.EndedAt, x.RoutePublishedVersion, x.ContingenciaRef,
	), x)
}

func (p *Postgres) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*rexecd.RouteExecution, error) {
	const q = `
		SELECT id, tenant_id, journey_id, route_id, operational_date, direction,
			effective_vehicle_id, effective_driver_id, status,
			started_at, ended_at, route_published_version, contingencia_ref::text AS contingencia_ref, created_at, updated_at
		FROM route_executions WHERE tenant_id=$1 AND id=$2`
	var x rexecd.RouteExecution
	if err := scanExecution(dbExec(ctx, p.pool).QueryRow(ctx, q, tenantID, id), &x); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &x, nil
}

func (p *Postgres) PatchExecution(ctx context.Context, tenantID, id uuid.UUID, u rexecd.RouteExecutionUpdate) (*rexecd.RouteExecution, error) {
	sets := []string{"status = $3", "updated_at = now()"}
	args := []any{tenantID, id, string(u.Status)}
	pos := 4

	if u.SetStartedAt {
		sets = append(sets, "started_at = $"+itoa(pos))
		args = append(args, u.StartedAt)
		pos++
	}
	if u.SetEndedAt {
		sets = append(sets, "ended_at = $"+itoa(pos))
		args = append(args, u.EndedAt)
		pos++
	}
	if u.SetRoutePublishedVersion {
		sets = append(sets, "route_published_version = $"+itoa(pos))
		args = append(args, u.RoutePublishedVersion)
		pos++
	}

	q := fmt.Sprintf(`
		UPDATE route_executions SET %s
		WHERE tenant_id=$1 AND id=$2
		RETURNING id, tenant_id, journey_id, route_id, operational_date, direction,
			effective_vehicle_id, effective_driver_id, status,
			started_at, ended_at, route_published_version, contingencia_ref::text AS contingencia_ref, created_at, updated_at`,
		strings.Join(sets, ", "),
	)
	var out rexecd.RouteExecution
	if err := scanExecution(dbExec(ctx, p.pool).QueryRow(ctx, q, args...), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (p *Postgres) UpdateAssignment(ctx context.Context, tenantID, id uuid.UUID, driverID uuid.UUID, status rexecd.RouteExecutionStatus) (*rexecd.RouteExecution, error) {
	const q = `
		UPDATE route_executions
		SET effective_driver_id=$3, status=$4, updated_at=now()
		WHERE tenant_id=$1 AND id=$2
		RETURNING id, tenant_id, journey_id, route_id, operational_date, direction,
			effective_vehicle_id, effective_driver_id, status,
			started_at, ended_at, route_published_version, contingencia_ref::text AS contingencia_ref, created_at, updated_at`
	var out rexecd.RouteExecution
	if err := scanExecution(dbExec(ctx, p.pool).QueryRow(ctx, q, tenantID, id, driverID, string(status)), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (p *Postgres) ListForDriverOperationalDate(ctx context.Context, tenantID, driverID uuid.UUID, operationalDate time.Time) ([]rexecd.RouteExecution, error) {
	const q = `
		SELECT id, tenant_id, journey_id, route_id, operational_date, direction,
			effective_vehicle_id, effective_driver_id, status,
			started_at, ended_at, route_published_version, contingencia_ref::text AS contingencia_ref, created_at, updated_at
		FROM route_executions
		WHERE tenant_id=$1 AND effective_driver_id=$2 AND operational_date=$3::date
		ORDER BY created_at ASC`
	rows, err := dbExec(ctx, p.pool).Query(ctx, q, tenantID, driverID, formatOperationalDateUTC(operationalDate))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var xs []rexecd.RouteExecution
	for rows.Next() {
		var x rexecd.RouteExecution
		if err := scanExecution(rows, &x); err != nil {
			return nil, err
		}
		xs = append(xs, x)
	}
	return xs, rows.Err()
}

// ListOpenInterruptedContingencyForOperationalDate lists tenant executions stuck in interrupted_contingency
// without any child row referencing them via contingencia_ref (RN-17.19 — visible to peers for assume).
func (p *Postgres) ListOpenInterruptedContingencyForOperationalDate(ctx context.Context, tenantID uuid.UUID, operationalDate time.Time) ([]rexecd.RouteExecution, error) {
	const q = `
		SELECT re.id, re.tenant_id, re.journey_id, re.route_id, re.operational_date, re.direction,
			re.effective_vehicle_id, re.effective_driver_id, re.status,
			re.started_at, re.ended_at, re.route_published_version, re.contingencia_ref::text AS contingencia_ref, re.created_at, re.updated_at
		FROM route_executions re
		WHERE re.tenant_id = $1
		  AND re.operational_date = $2::date
		  AND re.status = 'interrupted_contingency'
		  AND NOT EXISTS (
			SELECT 1 FROM route_executions c
			WHERE c.tenant_id = re.tenant_id AND c.contingencia_ref = re.id
		  )
		ORDER BY re.created_at ASC`
	rows, err := dbExec(ctx, p.pool).Query(ctx, q, tenantID, formatOperationalDateUTC(operationalDate))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var xs []rexecd.RouteExecution
	for rows.Next() {
		var x rexecd.RouteExecution
		if err := scanExecution(rows, &x); err != nil {
			return nil, err
		}
		xs = append(xs, x)
	}
	return xs, rows.Err()
}

func (p *Postgres) ListAdmin(ctx context.Context, filter rexecd.ExecutionListFilter) ([]rexecd.RouteExecution, int, error) {
	wheres := []string{"tenant_id = $1"}
	args := []any{filter.TenantID}
	argPos := 2

	if filter.OperationalDate != nil {
		wheres = append(wheres, fmt.Sprintf("operational_date = $%d::date", argPos))
		args = append(args, formatOperationalDateUTC(*filter.OperationalDate))
		argPos++
	}
	if filter.DriverID != nil {
		wheres = append(wheres, fmt.Sprintf("effective_driver_id = $%d", argPos))
		args = append(args, *filter.DriverID)
		argPos++
	}
	if filter.Status != nil {
		wheres = append(wheres, fmt.Sprintf("status = $%d", argPos))
		args = append(args, string(*filter.Status))
		argPos++
	}

	whereClause := strings.Join(wheres, " AND ")
	filterArgsCount := len(args)

	perPage := filter.PerPage
	if perPage < 1 {
		perPage = 20
	}
	if perPage > 100 {
		perPage = 100
	}
	page := filter.Page
	if page < 1 {
		page = 1
	}
	offset := (page - 1) * perPage

	countQ := "SELECT COUNT(*) FROM route_executions WHERE " + whereClause
	var total int
	if err := dbExec(ctx, p.pool).QueryRow(ctx, countQ, args[:filterArgsCount]...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listArgs := make([]any, 0, len(args)+2)
	listArgs = append(listArgs, args...)
	listArgs = append(listArgs, perPage, offset)

	listQ := fmt.Sprintf(`
		SELECT id, tenant_id, journey_id, route_id, operational_date, direction,
			effective_vehicle_id, effective_driver_id, status,
			started_at, ended_at, route_published_version, contingencia_ref::text AS contingencia_ref, created_at, updated_at
		FROM route_executions
		WHERE %s
		ORDER BY operational_date DESC, created_at DESC
		LIMIT $%d OFFSET $%d`,
		whereClause, argPos, argPos+1,
	)

	rows, err := dbExec(ctx, p.pool).Query(ctx, listQ, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var xs []rexecd.RouteExecution
	for rows.Next() {
		var x rexecd.RouteExecution
		if err := scanExecution(rows, &x); err != nil {
			return nil, 0, err
		}
		xs = append(xs, x)
	}
	return xs, total, rows.Err()
}

func (p *Postgres) HasContinuationInFlight(ctx context.Context, tenantID uuid.UUID, origExecutionID uuid.UUID) (bool, error) {
	const q = `
		SELECT EXISTS(
			SELECT 1 FROM route_executions
			WHERE tenant_id=$1 AND contingencia_ref=$2
			  AND status IN ('planned','in_progress')
		)`
	var ok bool
	err := dbExec(ctx, p.pool).QueryRow(ctx, q, tenantID, origExecutionID).Scan(&ok)
	return ok, err
}

func (p *Postgres) GetInProgressForJourney(ctx context.Context, tenantID, journeyID uuid.UUID) (*rexecd.RouteExecution, error) {
	const q = `
		SELECT id, tenant_id, journey_id, route_id, operational_date, direction,
			effective_vehicle_id, effective_driver_id, status,
			started_at, ended_at, route_published_version, contingencia_ref::text AS contingencia_ref, created_at, updated_at
		FROM route_executions
		WHERE tenant_id=$1 AND journey_id=$2 AND status='in_progress'
		ORDER BY started_at DESC NULLS LAST, created_at DESC
		LIMIT 1`
	var x rexecd.RouteExecution
	if err := scanExecution(dbExec(ctx, p.pool).QueryRow(ctx, q, tenantID, journeyID), &x); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &x, nil
}

func (p *Postgres) GetLatestForJourney(ctx context.Context, tenantID, journeyID uuid.UUID) (*rexecd.RouteExecution, error) {
	const q = `
		SELECT id, tenant_id, journey_id, route_id, operational_date, direction,
			effective_vehicle_id, effective_driver_id, status,
			started_at, ended_at, route_published_version, contingencia_ref::text AS contingencia_ref, created_at, updated_at
		FROM route_executions
		WHERE tenant_id=$1 AND journey_id=$2
		ORDER BY COALESCE(started_at, created_at) DESC NULLS LAST, created_at DESC
		LIMIT 1`
	var x rexecd.RouteExecution
	if err := scanExecution(dbExec(ctx, p.pool).QueryRow(ctx, q, tenantID, journeyID), &x); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &x, nil
}

// ─── Events ──────────────────────────────────────────────────────────────────

func (p *Postgres) FindByClientEventID(ctx context.Context, tenantID, clientEventID uuid.UUID) (*rexecd.ExecutionEvent, error) {
	const q = `
		SELECT id, tenant_id, journey_id::text, route_execution_id::text, event_type, passenger_id::text, pickup_point_id::text, payload::text,
			client_event_id, device_occurred_at, received_at
		FROM execution_events WHERE tenant_id=$1 AND client_event_id=$2`
	var ev rexecd.ExecutionEvent
	if err := scanEventRow(dbExec(ctx, p.pool).QueryRow(ctx, q, tenantID, clientEventID), &ev); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &ev, nil
}

func (p *Postgres) InsertEvent(ctx context.Context, ev *rexecd.ExecutionEvent) error {
	const q = `
		INSERT INTO execution_events (
			id, tenant_id, journey_id, route_execution_id, event_type,
			passenger_id, pickup_point_id, payload, client_event_id, device_occurred_at, received_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9,$10, now())
		RETURNING id, tenant_id, journey_id::text, route_execution_id::text, event_type, passenger_id::text, pickup_point_id::text, payload::text,
			client_event_id, device_occurred_at, received_at`
	err := scanEventRow(dbExec(ctx, p.pool).QueryRow(ctx, q,
		ev.ID, ev.TenantID, ev.JourneyID, ev.RouteExecutionID, string(ev.EventType),
		ev.PassengerID, ev.PickupPointID, payloadOrEmpty(ev.Payload),
		ev.ClientEventID, ev.DeviceOccurredAt,
	), ev)
	switch uniqueViolationConstraint(err) {
	case pgConstraintClientEvent:
		return rexecd.ClientEventReuseConflictError()
	case pgConstraintBoardingOnce:
		return rexecd.PassengerDuplicateOnExecutionError()
	default:
		return err
	}
}

func (p *Postgres) ListPassengerIDsBoardingResolvedForExecution(ctx context.Context, tenantID, routeExecutionID uuid.UUID) ([]uuid.UUID, error) {
	const q = `
		SELECT DISTINCT passenger_id
		FROM execution_events
		WHERE tenant_id = $1 AND route_execution_id = $2
		  AND passenger_id IS NOT NULL
		  AND event_type IN ('passenger_boarded', 'passenger_absent')`
	rows, err := dbExec(ctx, p.pool).Query(ctx, q, tenantID, routeExecutionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var pid uuid.UUID
		if err := rows.Scan(&pid); err != nil {
			return nil, err
		}
		out = append(out, pid)
	}
	return out, rows.Err()
}

func payloadOrEmpty(b []byte) any {
	if len(b) == 0 {
		return "{}"
	}
	return string(b)
}

func scanJourney(row pgx.Row) (*rexecd.DriverJourney, error) {
	var j rexecd.DriverJourney
	var opDate time.Time
	var (
		startLat, startLng sql.NullFloat64
		endLat, endLng     sql.NullFloat64
		ended              sql.NullTime
		status             string
	)

	err := row.Scan(
		&j.ID, &j.TenantID, &j.DriverID, &opDate, &status,
		&j.StartedAt, &startLat, &startLng, &ended, &endLat, &endLng,
		&j.CreatedAt, &j.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	j.Status = rexecd.JourneyStatus(status)
	j.OperationalDate = opDate.UTC().Truncate(24 * time.Hour)
	if startLat.Valid {
		v := startLat.Float64
		j.StartLat = &v
	}
	if startLng.Valid {
		v := startLng.Float64
		j.StartLng = &v
	}
	if ended.Valid {
		t := ended.Time
		j.EndedAt = &t
	}
	if endLat.Valid {
		v := endLat.Float64
		j.EndLat = &v
	}
	if endLng.Valid {
		v := endLng.Float64
		j.EndLng = &v
	}
	return &j, nil
}

func scanEventRow(row pgx.Row, ev *rexecd.ExecutionEvent) error {
	var (
		payloadStr sql.NullString
		journeyID  sql.NullString
		routeExeID sql.NullString
		passID     sql.NullString
		pickID     sql.NullString
		typ        string
	)

	err := row.Scan(
		&ev.ID, &ev.TenantID, &journeyID, &routeExeID, &typ,
		&passID, &pickID, &payloadStr, &ev.ClientEventID, &ev.DeviceOccurredAt, &ev.ReceivedAt,
	)
	if err != nil {
		return err
	}
	ev.EventType = rexecd.ExecutionEventType(typ)
	if journeyID.Valid {
		id, ierr := uuid.Parse(journeyID.String)
		if ierr != nil {
			return ierr
		}
		ev.JourneyID = &id
	}
	if routeExeID.Valid {
		id, ierr := uuid.Parse(routeExeID.String)
		if ierr != nil {
			return ierr
		}
		ev.RouteExecutionID = &id
	}
	if passID.Valid {
		id, ierr := uuid.Parse(passID.String)
		if ierr != nil {
			return ierr
		}
		ev.PassengerID = &id
	}
	if pickID.Valid {
		id, ierr := uuid.Parse(pickID.String)
		if ierr != nil {
			return ierr
		}
		ev.PickupPointID = &id
	}
	if payloadStr.Valid && payloadStr.String != "" {
		ev.Payload = []byte(payloadStr.String)
	}
	return nil
}
