// Package infrastructure provides PostgreSQL persistence for the vehicle bounded context.
package infrastructure

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

const pgUniqueViolation = "23505"

// RepositoryPostgres implements domain.Repository.
type RepositoryPostgres struct {
	db *pgxpool.Pool
}

// NewRepository creates a vehicle RepositoryPostgres.
func NewRepository(db *pgxpool.Pool) *RepositoryPostgres {
	return &RepositoryPostgres{db: db}
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation
}

// CreateWithBootstrapHistory inserts vehicle + initial status change in one transaction (RN-05.11).
func (r *RepositoryPostgres) CreateWithBootstrapHistory(ctx context.Context, v *domain.Vehicle, changedBy uuid.UUID) error {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const insertV = `
		INSERT INTO vehicles (
			id, tenant_id, license_plate, internal_code, brand, model,
			manufacture_year, passenger_capacity, vehicle_category, status, notes
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		RETURNING created_at, updated_at`

	err = tx.QueryRow(ctx, insertV,
		v.ID, v.TenantID, v.LicensePlate, v.InternalCode, v.Brand, v.Model,
		v.ManufactureYear, v.PassengerCapacity, v.VehicleCategory, string(v.Status), v.Notes,
	).Scan(&v.CreatedAt, &v.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return &domain.DuplicateLicensePlateError{Plate: v.LicensePlate}
		}
		return err
	}

	hid := uuid.New()
	const insertH = `
		INSERT INTO vehicle_status_changes (
			id, tenant_id, vehicle_id, from_status, to_status, changed_by, reason, notes
		) VALUES ($1,$2,$3,NULL,$4,$5,NULL,NULL)`
	_, err = tx.Exec(ctx, insertH, hid, v.TenantID, v.ID, string(v.Status), changedBy)
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// GetByID returns a vehicle by tenant and id.
func (r *RepositoryPostgres) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Vehicle, error) {
	const q = `
		SELECT id, tenant_id, license_plate, internal_code, brand, model,
		       manufacture_year, passenger_capacity, vehicle_category, status, notes, created_at, updated_at
		FROM vehicles WHERE tenant_id = $1 AND id = $2`
	return scanVehicle(r.db.QueryRow(ctx, q, tenantID, id))
}

// List returns paginated vehicles.
func (r *RepositoryPostgres) List(ctx context.Context, filter domain.VehicleFilter) ([]domain.Vehicle, int, error) {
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

	if filter.Status != nil {
		wheres += " AND status = $" + itoa(argPos)
		args = append(args, string(*filter.Status))
		argPos++
	}

	if s := trimSearch(filter.Search); s != "" {
		pat := "%" + s + "%"
		wheres += " AND (license_plate ILIKE $" + itoa(argPos) +
			" OR internal_code ILIKE $" + itoa(argPos) +
			" OR model ILIKE $" + itoa(argPos) + ")"
		args = append(args, pat)
		argPos++
	}

	countQ := "SELECT COUNT(*) FROM vehicles WHERE " + wheres
	var total int
	if err := r.db.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listQ := `SELECT id, tenant_id, license_plate, internal_code, brand, model,
		manufacture_year, passenger_capacity, vehicle_category, status, notes, created_at, updated_at
		FROM vehicles WHERE ` + wheres + ` ORDER BY created_at DESC, id DESC LIMIT $` + itoa(argPos) + ` OFFSET $` + itoa(argPos+1)
	args = append(args, limit, offset)

	rows, err := r.db.Query(ctx, listQ, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []domain.Vehicle
	for rows.Next() {
		v, err := scanVehicleRow(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *v)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// Update updates mutable vehicle fields (not status — use UpdateStatusWithHistory).
func (r *RepositoryPostgres) Update(ctx context.Context, v *domain.Vehicle) error {
	const q = `
		UPDATE vehicles SET
			license_plate = $3,
			internal_code = $4,
			brand = $5,
			model = $6,
			manufacture_year = $7,
			passenger_capacity = $8,
			vehicle_category = $9,
			notes = $10,
			updated_at = now()
		WHERE tenant_id = $1 AND id = $2
		RETURNING updated_at`
	err := r.db.QueryRow(ctx, q,
		v.TenantID, v.ID, v.LicensePlate, v.InternalCode, v.Brand, v.Model,
		v.ManufactureYear, v.PassengerCapacity, v.VehicleCategory, v.Notes,
	).Scan(&v.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &domain.VehicleNotFoundError{}
		}
		if isUniqueViolation(err) {
			return &domain.DuplicateLicensePlateError{Plate: v.LicensePlate}
		}
		return err
	}
	return nil
}

// UpdateStatusWithHistory applies a new status with history row (RN-05.11).
func (r *RepositoryPostgres) UpdateStatusWithHistory(ctx context.Context, tenantID, vehicleID uuid.UUID, newStatus domain.VehicleStatus, changedBy uuid.UUID, reason, notes *string) error {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var cur string
	err = tx.QueryRow(ctx, `SELECT status FROM vehicles WHERE tenant_id = $1 AND id = $2 FOR UPDATE`,
		tenantID, vehicleID).Scan(&cur)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &domain.VehicleNotFoundError{}
		}
		return err
	}
	if domain.VehicleStatus(cur) == newStatus {
		return tx.Commit(ctx) // no-op: nothing to write
	}

	if err := domain.ValidateStatusTransition(domain.VehicleStatus(cur), newStatus); err != nil {
		return err
	}

	hid := uuid.New()
	_, err = tx.Exec(ctx, `
		INSERT INTO vehicle_status_changes (
			id, tenant_id, vehicle_id, from_status, to_status, changed_by, reason, notes
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		hid, tenantID, vehicleID, cur, string(newStatus), changedBy, reason, notes,
	)
	if err != nil {
		return err
	}

	cmd, err := tx.Exec(ctx, `UPDATE vehicles SET status = $3, updated_at = now() WHERE tenant_id = $1 AND id = $2`,
		tenantID, vehicleID, string(newStatus))
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return &domain.VehicleNotFoundError{}
	}

	return tx.Commit(ctx)
}

// ListStatusHistory returns paginated status rows for a vehicle.
func (r *RepositoryPostgres) ListStatusHistory(ctx context.Context, filter domain.HistoryFilter) ([]domain.VehicleStatusChange, int, error) {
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

	args := []any{filter.TenantID, filter.VehicleID}
	wheres := "tenant_id = $1 AND vehicle_id = $2"
	argPos := 3

	if filter.From != nil {
		wheres += " AND changed_at >= $" + itoa(argPos)
		args = append(args, *filter.From)
		argPos++
	}
	if filter.To != nil {
		wheres += " AND changed_at <= $" + itoa(argPos)
		args = append(args, *filter.To)
		argPos++
	}

	var n int64
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM vehicles WHERE tenant_id = $1 AND id = $2`,
		filter.TenantID, filter.VehicleID).Scan(&n)
	if err != nil {
		return nil, 0, err
	}
	if n == 0 {
		return nil, 0, &domain.VehicleNotFoundError{}
	}

	countQ := "SELECT COUNT(*) FROM vehicle_status_changes WHERE " + wheres
	var total int
	if err := r.db.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listQ := `SELECT id, tenant_id, vehicle_id, from_status, to_status, changed_at, changed_by, reason, notes
		FROM vehicle_status_changes WHERE ` + wheres + ` ORDER BY changed_at DESC, id DESC LIMIT $` + itoa(argPos) + ` OFFSET $` + itoa(argPos+1)
	args = append(args, limit, offset)

	rows, err := r.db.Query(ctx, listQ, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []domain.VehicleStatusChange
	for rows.Next() {
		row, err := scanStatusChange(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *row)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// CountActivePlannedRoutes counts published routes for this vehicle (modulo-rotas.md §6.2; dados-gestao-rotas.md (módulo 08) — tabela `routes`).
func (r *RepositoryPostgres) CountActivePlannedRoutes(ctx context.Context, tenantID, vehicleID uuid.UUID) (int, error) {
	const q = `
		SELECT COUNT(*)::int
		FROM routes
		WHERE tenant_id = $1 AND vehicle_id = $2 AND status = 'published'`
	var n int
	err := r.db.QueryRow(ctx, q, tenantID, vehicleID).Scan(&n)
	return n, err
}

// HasActiveFixedCosts reports whether the vehicle has at least one non-terminated fixed cost.
func (r *RepositoryPostgres) HasActiveFixedCosts(ctx context.Context, tenantID, vehicleID uuid.UUID) (bool, error) {
	const q = `
		SELECT EXISTS(
			SELECT 1 FROM vehicle_fixed_costs
			WHERE tenant_id = $1 AND vehicle_id = $2 AND effective_until IS NULL
		)`
	var ok bool
	err := r.db.QueryRow(ctx, q, tenantID, vehicleID).Scan(&ok)
	return ok, err
}

// CreateFixedCost inserts a fixed cost row.
func (r *RepositoryPostgres) CreateFixedCost(ctx context.Context, fc *domain.VehicleFixedCost) error {
	const q = `
		INSERT INTO vehicle_fixed_costs (
			id, tenant_id, vehicle_id, category, description, amount, periodicity,
			effective_from, effective_until, created_by
		) VALUES ($1,$2,$3,$4,$5,$6::numeric,$7,$8,$9,$10)
		RETURNING created_at, updated_at`
	return r.db.QueryRow(ctx, q,
		fc.ID, fc.TenantID, fc.VehicleID, string(fc.Category), fc.Description, fc.Amount, string(fc.Periodicity),
		fc.EffectiveFrom, fc.EffectiveUntil, fc.CreatedBy,
	).Scan(&fc.CreatedAt, &fc.UpdatedAt)
}

// GetFixedCostByID loads a fixed cost by id scoped to tenant.
func (r *RepositoryPostgres) GetFixedCostByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.VehicleFixedCost, error) {
	const q = `
		SELECT id, tenant_id, vehicle_id, category, description, amount::text, periodicity,
		       effective_from, effective_until, created_by, created_at, updated_at
		FROM vehicle_fixed_costs WHERE tenant_id = $1 AND id = $2`
	return scanFixedCost(r.db.QueryRow(ctx, q, tenantID, id))
}

// ListFixedCostsByVehicle lists fixed costs for a vehicle.
func (r *RepositoryPostgres) ListFixedCostsByVehicle(ctx context.Context, tenantID, vehicleID uuid.UUID, activeOnly bool) ([]domain.VehicleFixedCost, error) {
	var n int64
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM vehicles WHERE tenant_id = $1 AND id = $2`, tenantID, vehicleID).Scan(&n)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, &domain.VehicleNotFoundError{}
	}

	q := `
		SELECT id, tenant_id, vehicle_id, category, description, amount::text, periodicity,
		       effective_from, effective_until, created_by, created_at, updated_at
		FROM vehicle_fixed_costs WHERE tenant_id = $1 AND vehicle_id = $2`
	args := []any{tenantID, vehicleID}
	if activeOnly {
		q += ` AND effective_until IS NULL`
	}
	q += ` ORDER BY effective_from DESC, id DESC`

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.VehicleFixedCost
	for rows.Next() {
		fc, err := scanFixedCostRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *fc)
	}
	return out, rows.Err()
}

// UpdateFixedCost updates an active fixed cost row.
func (r *RepositoryPostgres) UpdateFixedCost(ctx context.Context, fc *domain.VehicleFixedCost) error {
	const q = `
		UPDATE vehicle_fixed_costs SET
			category = $3,
			description = $4,
			amount = $5::numeric,
			periodicity = $6,
			effective_from = $7,
			updated_at = now()
		WHERE tenant_id = $1 AND id = $2 AND effective_until IS NULL
		RETURNING updated_at`
	err := r.db.QueryRow(ctx, q,
		fc.TenantID, fc.ID, string(fc.Category), fc.Description, fc.Amount, string(fc.Periodicity), fc.EffectiveFrom,
	).Scan(&fc.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// either not found or terminated
			prev, e2 := r.GetFixedCostByID(ctx, fc.TenantID, fc.ID)
			if e2 != nil {
				return e2
			}
			if prev.EffectiveUntil != nil {
				return &domain.FixedCostImmutableError{}
			}
			return &domain.FixedCostNotFoundError{}
		}
		return err
	}
	return nil
}

// TerminateFixedCost sets effective_until when currently active.
func (r *RepositoryPostgres) TerminateFixedCost(ctx context.Context, tenantID, id uuid.UUID, effectiveUntil time.Time) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE vehicle_fixed_costs SET effective_until = $3, updated_at = now()
		WHERE tenant_id = $1 AND id = $2 AND effective_until IS NULL`,
		tenantID, id, effectiveUntil)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		prev, err := r.GetFixedCostByID(ctx, tenantID, id)
		if err != nil {
			var nfe *domain.FixedCostNotFoundError
			if errors.As(err, &nfe) {
				return nfe
			}
			return err
		}
		if prev.EffectiveUntil != nil {
			return &domain.FixedCostAlreadyTerminatedError{}
		}
		return &domain.FixedCostNotFoundError{}
	}
	return nil
}

// --- scans ---

func scanVehicle(row pgx.Row) (*domain.Vehicle, error) {
	var v domain.Vehicle
	var internalCode, brand, model, notes, category *string
	var mfg *int32
	var status string
	err := row.Scan(
		&v.ID, &v.TenantID, &v.LicensePlate, &internalCode, &brand, &model,
		&mfg, &v.PassengerCapacity, &category, &status, &notes, &v.CreatedAt, &v.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &domain.VehicleNotFoundError{}
		}
		return nil, err
	}
	v.InternalCode, v.Brand, v.Model, v.Notes, v.VehicleCategory = internalCode, brand, model, notes, category
	if mfg != nil {
		y := int(*mfg)
		v.ManufactureYear = &y
	}
	v.Status = domain.VehicleStatus(status)
	return &v, nil
}

func scanVehicleRow(rows pgx.Rows) (*domain.Vehicle, error) {
	var v domain.Vehicle
	var internalCode, brand, model, notes, category *string
	var mfg *int32
	var status string
	err := rows.Scan(
		&v.ID, &v.TenantID, &v.LicensePlate, &internalCode, &brand, &model,
		&mfg, &v.PassengerCapacity, &category, &status, &notes, &v.CreatedAt, &v.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	v.InternalCode, v.Brand, v.Model, v.Notes, v.VehicleCategory = internalCode, brand, model, notes, category
	if mfg != nil {
		y := int(*mfg)
		v.ManufactureYear = &y
	}
	v.Status = domain.VehicleStatus(status)
	return &v, nil
}

func scanStatusChange(rows pgx.Rows) (*domain.VehicleStatusChange, error) {
	var h domain.VehicleStatusChange
	var from *string
	var to string
	var changedBy *uuid.UUID
	err := rows.Scan(
		&h.ID, &h.TenantID, &h.VehicleID, &from, &to, &h.ChangedAt, &changedBy, &h.Reason, &h.Notes,
	)
	if err != nil {
		return nil, err
	}
	if from != nil {
		fs := domain.VehicleStatus(*from)
		h.FromStatus = &fs
	}
	h.ToStatus = domain.VehicleStatus(to)
	h.ChangedBy = changedBy
	return &h, nil
}

func scanFixedCost(row pgx.Row) (*domain.VehicleFixedCost, error) {
	var fc domain.VehicleFixedCost
	var cat, per string
	var desc *string
	var effUntil *time.Time
	err := row.Scan(
		&fc.ID, &fc.TenantID, &fc.VehicleID, &cat, &desc, &fc.Amount, &per,
		&fc.EffectiveFrom, &effUntil, &fc.CreatedBy, &fc.CreatedAt, &fc.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &domain.FixedCostNotFoundError{}
		}
		return nil, err
	}
	fc.Category = domain.FixedCostCategory(cat)
	fc.Description = desc
	fc.Periodicity = domain.FixedCostPeriodicity(per)
	fc.EffectiveUntil = effUntil
	return &fc, nil
}

func scanFixedCostRow(rows pgx.Rows) (*domain.VehicleFixedCost, error) {
	var fc domain.VehicleFixedCost
	var cat, per string
	var desc *string
	var effUntil *time.Time
	err := rows.Scan(
		&fc.ID, &fc.TenantID, &fc.VehicleID, &cat, &desc, &fc.Amount, &per,
		&fc.EffectiveFrom, &effUntil, &fc.CreatedBy, &fc.CreatedAt, &fc.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	fc.Category = domain.FixedCostCategory(cat)
	fc.Description = desc
	fc.Periodicity = domain.FixedCostPeriodicity(per)
	fc.EffectiveUntil = effUntil
	return &fc, nil
}

func trimSearch(s string) string {
	// basic trim; callers should not pass SQL wildcards
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t') {
		s = s[:len(s)-1]
	}
	return s
}

func itoa(i int) string {
	// small ints only — pagination / arg positions
	if i == 0 {
		return "0"
	}
	var b [12]byte
	pos := len(b)
	ii := i
	for ii > 0 {
		pos--
		b[pos] = byte('0' + ii%10)
		ii /= 10
	}
	return string(b[pos:])
}
