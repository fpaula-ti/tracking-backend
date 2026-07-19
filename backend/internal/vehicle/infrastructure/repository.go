// Package infrastructure provides PostgreSQL persistence for the vehicle bounded context.
package infrastructure

import (
	"context"
	"errors"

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

// Create inserts a vehicle row.
func (r *RepositoryPostgres) Create(ctx context.Context, v *domain.Vehicle) error {
	const insertV = `
		INSERT INTO vehicles (
			id, tenant_id, carrier_id, license_plate, internal_code, brand, model,
			manufacture_year, passenger_capacity, vehicle_category, status, notes
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		RETURNING created_at, updated_at`

	err := r.db.QueryRow(ctx, insertV,
		v.ID, v.TenantID, v.CarrierID, v.LicensePlate, v.InternalCode, v.Brand, v.Model,
		v.ManufactureYear, v.PassengerCapacity, v.VehicleCategory, string(v.Status), v.Notes,
	).Scan(&v.CreatedAt, &v.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return &domain.DuplicateLicensePlateError{Plate: v.LicensePlate}
		}
		return err
	}
	return nil
}

// GetByID returns a vehicle by tenant and id.
func (r *RepositoryPostgres) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Vehicle, error) {
	const q = `
		SELECT id, tenant_id, carrier_id, license_plate, internal_code, brand, model,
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

	listQ := `SELECT id, tenant_id, carrier_id, license_plate, internal_code, brand, model,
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

// Update updates mutable vehicle fields (not status — use UpdateStatus).
func (r *RepositoryPostgres) Update(ctx context.Context, v *domain.Vehicle) error {
	const q = `
		UPDATE vehicles SET
			carrier_id = $3,
			license_plate = $4,
			internal_code = $5,
			brand = $6,
			model = $7,
			manufacture_year = $8,
			passenger_capacity = $9,
			vehicle_category = $10,
			notes = $11,
			updated_at = now()
		WHERE tenant_id = $1 AND id = $2
		RETURNING updated_at`
	err := r.db.QueryRow(ctx, q,
		v.TenantID, v.ID, v.CarrierID, v.LicensePlate, v.InternalCode, v.Brand, v.Model,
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

// UpdateStatus sets cadastral status without history (RN-05.8).
func (r *RepositoryPostgres) UpdateStatus(ctx context.Context, tenantID, vehicleID uuid.UUID, newStatus domain.VehicleStatus) error {
	cmd, err := r.db.Exec(ctx, `UPDATE vehicles SET status = $3, updated_at = now() WHERE tenant_id = $1 AND id = $2`,
		tenantID, vehicleID, string(newStatus))
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return &domain.VehicleNotFoundError{}
	}
	return nil
}

// CountActivePlannedRoutes counts published routes for this vehicle (modulo-rotas.md §6.2).
func (r *RepositoryPostgres) CountActivePlannedRoutes(ctx context.Context, tenantID, vehicleID uuid.UUID) (int, error) {
	const q = `
		SELECT COUNT(*)::int
		FROM routes
		WHERE tenant_id = $1 AND vehicle_id = $2 AND status = 'published'`
	var n int
	err := r.db.QueryRow(ctx, q, tenantID, vehicleID).Scan(&n)
	return n, err
}

// GetCarrierInTenant returns carrier status when it belongs to the tenant (RN-05.4).
func (r *RepositoryPostgres) GetCarrierInTenant(ctx context.Context, tenantID, carrierID uuid.UUID) (string, error) {
	var status string
	err := r.db.QueryRow(ctx, `SELECT status FROM carriers WHERE tenant_id = $1 AND id = $2`, tenantID, carrierID).Scan(&status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", &domain.CarrierNotFoundError{}
		}
		return "", err
	}
	return status, nil
}

func scanVehicle(row pgx.Row) (*domain.Vehicle, error) {
	var v domain.Vehicle
	var internalCode, brand, model, notes, category *string
	var mfg *int32
	var status string
	err := row.Scan(
		&v.ID, &v.TenantID, &v.CarrierID, &v.LicensePlate, &internalCode, &brand, &model,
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
		&v.ID, &v.TenantID, &v.CarrierID, &v.LicensePlate, &internalCode, &brand, &model,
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

func trimSearch(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t') {
		s = s[:len(s)-1]
	}
	return s
}

func itoa(i int) string {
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
