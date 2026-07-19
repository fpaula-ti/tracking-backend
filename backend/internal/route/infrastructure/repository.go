// Package infrastructure provides PostgreSQL persistence for the route bounded context.
package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

const pgUniqueViolation = "23505"
const pgUndefinedTable = "42P01"

// RepositoryPostgres implements domain.RouteRepository.
type RepositoryPostgres struct {
	db *pgxpool.Pool
}

// NewRepository creates a route RepositoryPostgres.
func NewRepository(db *pgxpool.Pool) *RepositoryPostgres {
	return &RepositoryPostgres{db: db}
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation
}

func (r *RepositoryPostgres) ValidateRouteAssignments(ctx context.Context, tenantID, carrierID, vehicleID, driverID uuid.UUID) error {
	const q = `
		SELECT
			EXISTS(SELECT 1 FROM carriers WHERE id = $2 AND tenant_id = $1),
			EXISTS(SELECT 1 FROM vehicles WHERE id = $3 AND tenant_id = $1 AND carrier_id = $2),
			EXISTS(SELECT 1 FROM drivers WHERE id = $4 AND tenant_id = $1)`
	var cOK, vOK, dOK bool
	if err := r.db.QueryRow(ctx, q, tenantID, carrierID, vehicleID, driverID).Scan(&cOK, &vOK, &dOK); err != nil {
		return err
	}
	if !cOK {
		return &domain.CrossTenantReferenceError{Field: "carrier_id"}
	}
	if !vOK {
		return &domain.VehicleCarrierMismatchError{}
	}
	if !dOK {
		return &domain.CrossTenantReferenceError{Field: "driver_id"}
	}
	return nil
}

func (r *RepositoryPostgres) Create(ctx context.Context, rt *domain.Route) error {
	at, perr := time.Parse("15:04", rt.ArrivalDeadline)
	if perr != nil {
		return fmt.Errorf("arrival_deadline: %w", perr)
	}
	st := string(rt.Status)
	if st == "" {
		st = string(domain.RouteStatusDraft)
	}
	op := string(rt.OperationalStatus)
	if op == "" {
		op = string(domain.OperationalInactive)
	}
	ap := string(rt.ApprovalStatus)
	if ap == "" {
		ap = string(domain.ApprovalApproved)
	}
	const q = `
		INSERT INTO routes (
			id, tenant_id, carrier_id, vehicle_id, driver_id,
			internal_code, code, name, arrival_deadline, unit_cost,
			status, operational_status, approval_status, published_version
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::time,$10,$11,$12,$13,$14)
		RETURNING operational_status_changed_at, created_at, updated_at`
	err := r.db.QueryRow(ctx, q,
		rt.ID, rt.TenantID, rt.CarrierID, rt.VehicleID, rt.DriverID,
		rt.InternalCode, rt.Code, rt.Name, at, rt.UnitCost,
		st, op, ap, rt.PublishedVersion,
	).Scan(&rt.OperationalStatusChangedAt, &rt.CreatedAt, &rt.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.ConstraintName == "uq_routes_tenant_internal_code" {
				return fmt.Errorf("internal_code collision: %w", err)
			}
			return &domain.DuplicateRouteCodeError{}
		}
		return err
	}
	rt.OperationalStatus = domain.OperationalStatus(op)
	rt.ApprovalStatus = domain.ApprovalStatus(ap)
	if !rt.ApprovalStatus.Valid() {
		rt.ApprovalStatus = domain.ApprovalApproved
	}
	return nil
}

func (r *RepositoryPostgres) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Route, error) {
	const q = `
		SELECT id, tenant_id, carrier_id, vehicle_id, driver_id, internal_code, code, name, arrival_deadline, unit_cost,
		       encoded_polyline, estimated_distance_km, estimated_travel_duration_min, geometry_calculated_at,
		       status, operational_status, approval_status, operational_status_changed_at,
		       published_version, last_published_at, parameters_snapshot,
		       duration_override_approved, duration_override_approved_by, duration_override_approved_at,
		       created_at, updated_at
		FROM routes WHERE tenant_id = $1 AND id = $2`
	return scanRouteRow(r.db.QueryRow(ctx, q, tenantID, id))
}

func (r *RepositoryPostgres) List(ctx context.Context, filter domain.RouteFilter) ([]domain.Route, int, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	page := filter.Page
	if page < 1 {
		page = 1
	}
	offset := (page - 1) * limit

	args := []any{filter.TenantID}
	wheres := "tenant_id = $1"
	argPos := 2

	if filter.CarrierID != nil {
		wheres += fmt.Sprintf(" AND carrier_id = $%d", argPos)
		args = append(args, *filter.CarrierID)
		argPos++
	}
	if filter.Status != nil {
		wheres += fmt.Sprintf(" AND status = $%d", argPos)
		args = append(args, string(*filter.Status))
		argPos++
	}
	if filter.OperationalStatus != nil {
		wheres += fmt.Sprintf(" AND operational_status = $%d", argPos)
		args = append(args, string(*filter.OperationalStatus))
		argPos++
	}
	if filter.ApprovalStatus != nil {
		wheres += fmt.Sprintf(" AND approval_status = $%d", argPos)
		args = append(args, string(*filter.ApprovalStatus))
		argPos++
	}
	if filter.VehicleID != nil {
		wheres += fmt.Sprintf(" AND vehicle_id = $%d", argPos)
		args = append(args, *filter.VehicleID)
		argPos++
	}
	if filter.DriverID != nil {
		wheres += fmt.Sprintf(" AND driver_id = $%d", argPos)
		args = append(args, *filter.DriverID)
		argPos++
	}
	q := strings.TrimSpace(filter.Search)
	if q != "" {
		pat := "%" + q + "%"
		wheres += fmt.Sprintf(" AND (name ILIKE $%d OR code ILIKE $%d OR internal_code ILIKE $%d)", argPos, argPos, argPos)
		args = append(args, pat)
		argPos++
	}

	// Listagem: não carregar encoded_polyline nem parameters_snapshot (podem ser MB por linha).
	listQ := `
		SELECT id, tenant_id, carrier_id, vehicle_id, driver_id, internal_code, code, name, arrival_deadline, unit_cost,
		       estimated_distance_km, estimated_travel_duration_min, geometry_calculated_at,
		       status, operational_status, approval_status, operational_status_changed_at,
		       published_version, last_published_at,
		       duration_override_approved, duration_override_approved_by, duration_override_approved_at,
		       created_at, updated_at,
		       COUNT(*) OVER()::int AS _list_total
		FROM routes WHERE ` + wheres + `
		ORDER BY created_at DESC, id DESC
		LIMIT $` + fmt.Sprint(argPos) + ` OFFSET $` + fmt.Sprint(argPos+1)
	args = append(args, limit, offset)

	rows, err := r.db.Query(ctx, listQ, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []domain.Route
	var total int
	for rows.Next() {
		rt, rowTotal, err := scanRouteListRow(rows)
		if err != nil {
			return nil, 0, err
		}
		if len(out) == 0 {
			total = rowTotal
		}
		out = append(out, *rt)
	}
	return out, total, rows.Err()
}

func (r *RepositoryPostgres) Update(ctx context.Context, rt *domain.Route) error {
	at, perr := time.Parse("15:04", rt.ArrivalDeadline)
	if perr != nil {
		return perr
	}
	const q = `
		UPDATE routes SET
			carrier_id = $3,
			vehicle_id = $4,
			driver_id = $5,
			name = $6,
			code = $7,
			arrival_deadline = $8::time,
			unit_cost = $9,
			updated_at = now()
		WHERE tenant_id = $1 AND id = $2
		RETURNING updated_at`
	err := r.db.QueryRow(ctx, q,
		rt.TenantID, rt.ID, rt.CarrierID, rt.VehicleID, rt.DriverID, rt.Name, rt.Code, at, rt.UnitCost,
	).Scan(&rt.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &domain.RouteNotFoundError{}
		}
		if isUniqueViolation(err) {
			return &domain.DuplicateRouteCodeError{}
		}
		return err
	}
	return nil
}

func (r *RepositoryPostgres) UpdateGeometry(ctx context.Context, tenantID, id uuid.UUID, polyline string, distanceKm float64, durationMin int, clearDurationOverride bool) error {
	var q string
	var args []any
	if clearDurationOverride {
		q = `
			UPDATE routes SET
				encoded_polyline = $3,
				estimated_distance_km = $4,
				estimated_travel_duration_min = $5,
				geometry_calculated_at = now(),
				duration_override_approved = false,
				duration_override_approved_by = NULL,
				duration_override_approved_at = NULL,
				updated_at = now()
			WHERE tenant_id = $1 AND id = $2`
		args = []any{tenantID, id, polyline, distanceKm, durationMin}
	} else {
		q = `
			UPDATE routes SET
				encoded_polyline = $3,
				estimated_distance_km = $4,
				estimated_travel_duration_min = $5,
				geometry_calculated_at = now(),
				updated_at = now()
			WHERE tenant_id = $1 AND id = $2`
		args = []any{tenantID, id, polyline, distanceKm, durationMin}
	}
	cmd, err := r.db.Exec(ctx, q, args...)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return &domain.RouteNotFoundError{}
	}
	return nil
}

func (r *RepositoryPostgres) UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.RouteStatus) error {
	const q = `UPDATE routes SET status = $3, updated_at = now() WHERE tenant_id = $1 AND id = $2`
	cmd, err := r.db.Exec(ctx, q, tenantID, id, string(status))
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return &domain.RouteNotFoundError{}
	}
	return nil
}

func (r *RepositoryPostgres) ApproveDurationOverride(ctx context.Context, tenantID, id, approvedBy uuid.UUID) error {
	const q = `
		UPDATE routes SET
			duration_override_approved = true,
			duration_override_approved_by = $3,
			duration_override_approved_at = now(),
			updated_at = now()
		WHERE tenant_id = $1 AND id = $2`
	cmd, err := r.db.Exec(ctx, q, tenantID, id, approvedBy)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return &domain.RouteNotFoundError{}
	}
	return nil
}

func (r *RepositoryPostgres) Publish(ctx context.Context, tenantID, id uuid.UUID, snapshot json.RawMessage) error {
	const q = `
		UPDATE routes SET
			status = 'published',
			published_version = published_version + 1,
			last_published_at = now(),
			parameters_snapshot = $3,
			updated_at = now()
		WHERE tenant_id = $1 AND id = $2 AND status <> 'archived'`
	cmd, err := r.db.Exec(ctx, q, tenantID, id, snapshot)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return &domain.RouteNotFoundError{}
	}
	return nil
}

func (r *RepositoryPostgres) HasActiveExecutions(ctx context.Context, tenantID, id uuid.UUID) (bool, error) {
	const q = `
		SELECT EXISTS(
			SELECT 1 FROM route_executions
			WHERE tenant_id = $1 AND route_id = $2
			  AND status NOT IN ('completed', 'cancelled')
		)`
	var ok bool
	err := r.db.QueryRow(ctx, q, tenantID, id).Scan(&ok)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgUndefinedTable {
			return false, nil
		}
		return false, err
	}
	return ok, nil
}

// SetOperationalStatus updates routes.operational_status when it differs from the current value.
func (r *RepositoryPostgres) SetOperationalStatus(ctx context.Context, tenantID, routeID uuid.UUID, status domain.OperationalStatus) error {
	const q = `
		UPDATE routes SET
			operational_status = $3::varchar(20),
			operational_status_changed_at = CASE
				WHEN operational_status::text IS DISTINCT FROM $3::text THEN now()
				ELSE operational_status_changed_at
			END,
			updated_at = CASE
				WHEN operational_status::text IS DISTINCT FROM $3::text THEN now()
				ELSE updated_at
			END
		WHERE tenant_id = $1 AND id = $2`
	cmd, err := r.db.Exec(ctx, q, tenantID, routeID, string(status))
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return &domain.RouteNotFoundError{}
	}
	return nil
}

// ListRoutesPendingInactive returns routes in inactive_pending for the deactivation worker.
func (r *RepositoryPostgres) ListRoutesPendingInactive(ctx context.Context, limit int) ([]domain.PendingRoute, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	const q = `
		SELECT tenant_id, id
		FROM routes
		WHERE operational_status = 'inactive_pending'
		ORDER BY operational_status_changed_at ASC
		LIMIT $1`
	rows, err := r.db.Query(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.PendingRoute
	for rows.Next() {
		var pr domain.PendingRoute
		if err := rows.Scan(&pr.TenantID, &pr.RouteID); err != nil {
			return nil, err
		}
		out = append(out, pr)
	}
	return out, rows.Err()
}

// SetApprovalStatus updates routes.approval_status.
func (r *RepositoryPostgres) SetApprovalStatus(ctx context.Context, tenantID, routeID uuid.UUID, status domain.ApprovalStatus) error {
	const q = `UPDATE routes SET approval_status = $3, updated_at = now() WHERE tenant_id = $1 AND id = $2`
	cmd, err := r.db.Exec(ctx, q, tenantID, routeID, string(status))
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return &domain.RouteNotFoundError{}
	}
	return nil
}

// HardDeleteProposalRoute removes a draft route awaiting approval and its pickup points, clearing passenger links.
func (r *RepositoryPostgres) HardDeleteProposalRoute(ctx context.Context, tenantID, routeID uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	var committed bool
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	const unassign = `
		UPDATE passengers
		SET route_id = NULL, pickup_point_id = NULL, updated_at = now()
		WHERE tenant_id = $1 AND route_id = $2`
	if _, err := tx.Exec(ctx, unassign, tenantID, routeID); err != nil {
		return err
	}
	const delPP = `DELETE FROM pickup_points WHERE tenant_id = $1 AND route_id = $2`
	if _, err := tx.Exec(ctx, delPP, tenantID, routeID); err != nil {
		return err
	}
	const delR = `
		DELETE FROM routes
		WHERE tenant_id = $1 AND id = $2 AND status = 'draft' AND approval_status = 'awaiting_approval'`
	cmd, err := tx.Exec(ctx, delR, tenantID, routeID)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return &domain.RouteProposalStateError{}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	committed = true
	return nil
}

// GetLatestRouteVehicleDriverDeadline returns vehicle, driver and arrival_deadline from the latest non-archived route for the tenant.
func (r *RepositoryPostgres) GetLatestRouteVehicleDriverDeadline(ctx context.Context, tenantID uuid.UUID) (uuid.UUID, uuid.UUID, string, error) {
	const q = `
		SELECT vehicle_id, driver_id, arrival_deadline
		FROM routes
		WHERE tenant_id = $1 AND status <> 'archived'
		ORDER BY updated_at DESC, id DESC
		LIMIT 1`
	var vid, did uuid.UUID
	var ad time.Time
	err := r.db.QueryRow(ctx, q, tenantID).Scan(&vid, &did, &ad)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, uuid.Nil, "", &domain.NoTemplateRouteError{}
		}
		return uuid.Nil, uuid.Nil, "", err
	}
	return vid, did, fmt.Sprintf("%02d:%02d", ad.Hour(), ad.Minute()), nil
}

// NextInternalCodeSequence atomically allocates the next per-carrier sequence for internal_code.
func (r *RepositoryPostgres) NextInternalCodeSequence(ctx context.Context, tenantID, carrierID uuid.UUID) (int, error) {
	const q = `
		INSERT INTO route_internal_code_counters (tenant_id, carrier_id, next_seq)
		VALUES ($1, $2, 1)
		ON CONFLICT (tenant_id, carrier_id) DO UPDATE
			SET next_seq = route_internal_code_counters.next_seq + 1,
			    updated_at = now()
		RETURNING next_seq`
	var seq int
	if err := r.db.QueryRow(ctx, q, tenantID, carrierID).Scan(&seq); err != nil {
		return 0, err
	}
	return seq, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanRouteListRow(row rowScanner) (*domain.Route, int, error) {
	var rt domain.Route
	var dist *float64
	var dur *int
	var unitCost *float64
	var geomAt, lastPub, apprAt *time.Time
	var apprBy *uuid.UUID
	var status, opStatus, apprStatus string
	var ad time.Time
	var total int
	if err := row.Scan(
		&rt.ID, &rt.TenantID, &rt.CarrierID, &rt.VehicleID, &rt.DriverID,
		&rt.InternalCode, &rt.Code, &rt.Name, &ad, &unitCost,
		&dist, &dur, &geomAt,
		&status, &opStatus, &apprStatus, &rt.OperationalStatusChangedAt,
		&rt.PublishedVersion, &lastPub,
		&rt.DurationOverrideApproved, &apprBy, &apprAt,
		&rt.CreatedAt, &rt.UpdatedAt,
		&total,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, 0, &domain.RouteNotFoundError{}
		}
		return nil, 0, err
	}
	rt.EstimatedDistanceKm = dist
	rt.EstimatedTravelDurationMin = dur
	rt.UnitCost = unitCost
	rt.GeometryCalculatedAt = geomAt
	rt.Status = domain.RouteStatus(status)
	rt.OperationalStatus = domain.OperationalStatus(opStatus)
	rt.ApprovalStatus = domain.ApprovalStatus(apprStatus)
	if !rt.ApprovalStatus.Valid() {
		rt.ApprovalStatus = domain.ApprovalApproved
	}
	rt.LastPublishedAt = lastPub
	rt.DurationOverrideApprovedBy = apprBy
	rt.DurationOverrideApprovedAt = apprAt
	rt.ArrivalDeadline = fmt.Sprintf("%02d:%02d", ad.Hour(), ad.Minute())
	return &rt, total, nil
}

func scanRouteRow(row rowScanner) (*domain.Route, error) {
	var rt domain.Route
	var poly *string
	var dist *float64
	var dur *int
	var unitCost *float64
	var geomAt, lastPub, apprAt *time.Time
	var snap []byte
	var apprBy *uuid.UUID
	var status, opStatus, apprStatus string
	var ad time.Time
	if err := row.Scan(
		&rt.ID, &rt.TenantID, &rt.CarrierID, &rt.VehicleID, &rt.DriverID,
		&rt.InternalCode, &rt.Code, &rt.Name, &ad, &unitCost,
		&poly, &dist, &dur, &geomAt,
		&status, &opStatus, &apprStatus, &rt.OperationalStatusChangedAt,
		&rt.PublishedVersion, &lastPub, &snap,
		&rt.DurationOverrideApproved, &apprBy, &apprAt,
		&rt.CreatedAt, &rt.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &domain.RouteNotFoundError{}
		}
		return nil, err
	}
	rt.EncodedPolyline = poly
	rt.EstimatedDistanceKm = dist
	rt.EstimatedTravelDurationMin = dur
	rt.UnitCost = unitCost
	rt.GeometryCalculatedAt = geomAt
	rt.Status = domain.RouteStatus(status)
	rt.OperationalStatus = domain.OperationalStatus(opStatus)
	rt.ApprovalStatus = domain.ApprovalStatus(apprStatus)
	if !rt.ApprovalStatus.Valid() {
		rt.ApprovalStatus = domain.ApprovalApproved
	}
	rt.LastPublishedAt = lastPub
	rt.ParametersSnapshot = snap
	rt.DurationOverrideApprovedBy = apprBy
	rt.DurationOverrideApprovedAt = apprAt
	rt.ArrivalDeadline = fmt.Sprintf("%02d:%02d", ad.Hour(), ad.Minute())
	return &rt, nil
}

var _ domain.RouteRepository = (*RepositoryPostgres)(nil)
