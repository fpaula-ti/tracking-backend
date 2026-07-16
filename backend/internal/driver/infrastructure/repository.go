// Package infrastructure provides PostgreSQL persistence for the driver bounded context.
package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/driver/domain"
)

const pgUniqueViolation = "23505"

// RepositoryPostgres implements domain.DriverRepository and domain.DriverMonthlyCostRepository.
type RepositoryPostgres struct {
	db *pgxpool.Pool
}

// NewRepository creates a driver RepositoryPostgres.
func NewRepository(db *pgxpool.Pool) *RepositoryPostgres {
	return &RepositoryPostgres{db: db}
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation
}

func (r *RepositoryPostgres) CreateDriverWithAuth(ctx context.Context, in domain.CreateDriverAuthInput) (domain.CreateDriverAuthOutput, error) {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return domain.CreateDriverAuthOutput{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	userID := uuid.New()
	driverID := uuid.New()
	credID := uuid.New()

	const insertUser = `
		INSERT INTO users (id, tenant_id, name, email, phone, cognito_sub, status)
		VALUES ($1, $2, $3, $4, $5, NULL, 'active')
		RETURNING created_at, updated_at`
	var uCreated, uUpdated time.Time
	if err := tx.QueryRow(ctx, insertUser,
		userID, in.TenantID, in.Name, in.Email, in.Phone,
	).Scan(&uCreated, &uUpdated); err != nil {
		return domain.CreateDriverAuthOutput{}, err
	}

	const insertCred = `
		INSERT INTO driver_credentials (id, user_id, tenant_id, tenant_code, personal_code, password_hash, temp_password)
		VALUES ($1, $2, $3, $4, $5, $6, true)`
	if _, err := tx.Exec(ctx, insertCred,
		credID, userID, in.TenantID, in.TenantCode, in.PersonalCode, in.PasswordHash,
	); err != nil {
		return domain.CreateDriverAuthOutput{}, err
	}

	const insertRole = `
		INSERT INTO user_roles (user_id, role_id, tenant_id) VALUES ($1, $2, $3)`
	if _, err := tx.Exec(ctx, insertRole, userID, in.DriverRoleID, in.TenantID); err != nil {
		return domain.CreateDriverAuthOutput{}, err
	}

	const insertDriver = `
		INSERT INTO drivers (
			id, tenant_id, user_id, name, document, cnh_number, cnh_expiry,
			email, phone, address_street, address_number, address_neighborhood,
			address_city, address_state, base_lat, base_lng, status, notes
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, 'active', $17
		)
		RETURNING created_at, updated_at`
	var dCreated, dUpdated time.Time
	if err := tx.QueryRow(ctx, insertDriver,
		driverID, in.TenantID, userID, in.Name, in.Document, in.CNHNumber, in.CNHExpiry,
		in.Email, in.Phone, in.AddressStreet, in.AddressNumber, in.AddressNeighborhood,
		in.AddressCity, in.AddressState, in.BaseLat, in.BaseLng, in.Notes,
	).Scan(&dCreated, &dUpdated); err != nil {
		if isUniqueViolation(err) {
			return domain.CreateDriverAuthOutput{}, &domain.DuplicateDriverDocumentError{}
		}
		return domain.CreateDriverAuthOutput{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.CreateDriverAuthOutput{}, err
	}
	return domain.CreateDriverAuthOutput{DriverID: driverID, UserID: userID}, nil
}

func (r *RepositoryPostgres) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Driver, error) {
	const q = `
		SELECT id, tenant_id, user_id, name, document, cnh_number, cnh_expiry,
		       email, phone, address_street, address_number, address_neighborhood,
		       address_city, address_state, base_lat, base_lng, status, notes, created_at, updated_at
		FROM drivers WHERE tenant_id = $1 AND id = $2`
	return scanDriverRow(r.db.QueryRow(ctx, q, tenantID, id))
}

func (r *RepositoryPostgres) GetByUserID(ctx context.Context, tenantID, userID uuid.UUID) (*domain.Driver, error) {
	const q = `
		SELECT id, tenant_id, user_id, name, document, cnh_number, cnh_expiry,
		       email, phone, address_street, address_number, address_neighborhood,
		       address_city, address_state, base_lat, base_lng, status, notes, created_at, updated_at
		FROM drivers WHERE tenant_id = $1 AND user_id = $2`
	return scanDriverRow(r.db.QueryRow(ctx, q, tenantID, userID))
}

func (r *RepositoryPostgres) List(ctx context.Context, filter domain.DriverFilter) ([]domain.Driver, int, error) {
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
		wheres += fmt.Sprintf(" AND status = $%d", argPos)
		args = append(args, string(*filter.Status))
		argPos++
	}
	if filter.CNHAlert != nil {
		switch *filter.CNHAlert {
		case domain.CNHAlertExpired:
			wheres += fmt.Sprintf(" AND cnh_expiry IS NOT NULL AND cnh_expiry < CURRENT_DATE")
		case domain.CNHAlertExpiring:
			wheres += fmt.Sprintf(" AND cnh_expiry IS NOT NULL AND cnh_expiry >= CURRENT_DATE AND cnh_expiry <= CURRENT_DATE + INTERVAL '%d days'", domain.CNHExpiringWindowDays)
		}
	}
	q := strings.TrimSpace(filter.Search)
	if q != "" {
		pat := "%" + q + "%"
		wheres += fmt.Sprintf(` AND (
			name ILIKE $%d OR document ILIKE $%d OR cnh_number ILIKE $%d
		)`, argPos, argPos, argPos)
		args = append(args, pat)
		argPos++
	}

	countQ := "SELECT COUNT(*)::int FROM drivers WHERE " + wheres
	var total int
	if err := r.db.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listQ := `
		SELECT id, tenant_id, user_id, name, document, cnh_number, cnh_expiry,
		       email, phone, address_street, address_number, address_neighborhood,
		       address_city, address_state, base_lat, base_lng, status, notes, created_at, updated_at
		FROM drivers WHERE ` + wheres + `
		ORDER BY created_at DESC, id DESC
		LIMIT $` + fmt.Sprint(argPos) + ` OFFSET $` + fmt.Sprint(argPos+1)
	args = append(args, limit, offset)

	rows, err := r.db.Query(ctx, listQ, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []domain.Driver
	for rows.Next() {
		d, err := scanDriverRow(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *d)
	}
	return out, total, rows.Err()
}

func (r *RepositoryPostgres) Update(ctx context.Context, d *domain.Driver) error {
	const q = `
		UPDATE drivers SET
			name = $3,
			document = $4,
			cnh_number = $5,
			cnh_expiry = $6,
			email = $7,
			phone = $8,
			address_street = $9,
			address_number = $10,
			address_neighborhood = $11,
			address_city = $12,
			address_state = $13,
			base_lat = $14,
			base_lng = $15,
			notes = $16,
			updated_at = now()
		WHERE tenant_id = $1 AND id = $2
		RETURNING updated_at`
	err := r.db.QueryRow(ctx, q,
		d.TenantID, d.ID, d.Name, d.Document, d.CNHNumber, d.CNHExpiry,
		d.Email, d.Phone, d.AddressStreet, d.AddressNumber, d.AddressNeighborhood,
		d.AddressCity, d.AddressState, d.BaseLat, d.BaseLng, d.Notes,
	).Scan(&d.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &domain.DriverNotFoundError{}
		}
		if isUniqueViolation(err) {
			return &domain.DuplicateDriverDocumentError{}
		}
		return err
	}
	return nil
}

func (r *RepositoryPostgres) UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.DriverStatus) error {
	const q = `UPDATE drivers SET status = $3, updated_at = now() WHERE tenant_id = $1 AND id = $2`
	cmd, err := r.db.Exec(ctx, q, tenantID, id, string(status))
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return &domain.DriverNotFoundError{}
	}
	return nil
}

func (r *RepositoryPostgres) HasActivePlannedRoutes(ctx context.Context, tenantID, driverID uuid.UUID) (int, error) {
	const q = `
		SELECT COUNT(*)::int
		FROM routes
		WHERE tenant_id = $1 AND driver_id = $2 AND status = 'published'`
	var n int
	err := r.db.QueryRow(ctx, q, tenantID, driverID).Scan(&n)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "42P01" {
			return 0, nil
		}
		return 0, err
	}
	return n, nil
}

func (r *RepositoryPostgres) SetInactiveRevokeTokens(ctx context.Context, tenantID, driverID, userID uuid.UUID) error {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const upd = `UPDATE drivers SET status = 'inactive', updated_at = now() WHERE tenant_id = $1 AND id = $2`
	cmd, err := tx.Exec(ctx, upd, tenantID, driverID)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return &domain.DriverNotFoundError{}
	}

	const rev = `UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`
	if _, err := tx.Exec(ctx, rev, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *RepositoryPostgres) Create(ctx context.Context, c *domain.DriverMonthlyCost) error {
	const q = `
		INSERT INTO driver_monthly_costs (id, tenant_id, driver_id, year_month, amount, notes, created_by)
		VALUES ($1, $2, $3, $4, $5::decimal, $6, $7)
		RETURNING created_at`
	err := r.db.QueryRow(ctx, q,
		c.ID, c.TenantID, c.DriverID, c.YearMonth, c.Amount, c.Notes, c.CreatedBy,
	).Scan(&c.CreatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return &domain.MonthlyCostDuplicateActiveError{}
		}
		return err
	}
	return nil
}

func (r *RepositoryPostgres) GetActive(ctx context.Context, tenantID, driverID uuid.UUID, yearMonth string) (*domain.DriverMonthlyCost, error) {
	const q = `
		SELECT id, tenant_id, driver_id, year_month, amount::text, notes, created_by, created_at, superseded_by_id
		FROM driver_monthly_costs
		WHERE tenant_id = $1 AND driver_id = $2 AND year_month = $3 AND superseded_by_id IS NULL`
	return scanMonthlyCostRow(r.db.QueryRow(ctx, q, tenantID, driverID, yearMonth))
}

func (r *RepositoryPostgres) GetMonthlyCostByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.DriverMonthlyCost, error) {
	const q = `
		SELECT id, tenant_id, driver_id, year_month, amount::text, notes, created_by, created_at, superseded_by_id
		FROM driver_monthly_costs WHERE tenant_id = $1 AND id = $2`
	return scanMonthlyCostRow(r.db.QueryRow(ctx, q, tenantID, id))
}

func (r *RepositoryPostgres) ListByDriver(ctx context.Context, tenantID, driverID uuid.UUID, year *int, includeHistory bool) ([]domain.DriverMonthlyCost, error) {
	args := []any{tenantID, driverID}
	wheres := "tenant_id = $1 AND driver_id = $2"
	argPos := 3
	if !includeHistory {
		wheres += " AND superseded_by_id IS NULL"
	}
	if year != nil {
		wheres += fmt.Sprintf(" AND SUBSTRING(year_month, 1, 4) = $%d", argPos)
		args = append(args, fmt.Sprintf("%04d", *year))
		argPos++
	}
	q := `
		SELECT id, tenant_id, driver_id, year_month, amount::text, notes, created_by, created_at, superseded_by_id
		FROM driver_monthly_costs WHERE ` + wheres + `
		ORDER BY year_month DESC, created_at DESC`
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.DriverMonthlyCost
	for rows.Next() {
		c, err := scanMonthlyCostRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

func (r *RepositoryPostgres) CorrectLedger(ctx context.Context, tenantID, driverID, oldCostID uuid.UUID, yearMonth string, amount string, notes *string, createdBy uuid.UUID) (*domain.DriverMonthlyCost, error) {
	newID := uuid.New()
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const upd = `
		UPDATE driver_monthly_costs SET superseded_by_id = $1
		WHERE tenant_id = $2 AND driver_id = $3 AND id = $4 AND superseded_by_id IS NULL`
	cmd, err := tx.Exec(ctx, upd, newID, tenantID, driverID, oldCostID)
	if err != nil {
		return nil, err
	}
	if cmd.RowsAffected() == 0 {
		return nil, &domain.MonthlyCostNotFoundError{}
	}

	const ins = `
		INSERT INTO driver_monthly_costs (id, tenant_id, driver_id, year_month, amount, notes, created_by)
		VALUES ($1, $2, $3, $4, $5::decimal, $6, $7)
		RETURNING created_at`
	var createdAt time.Time
	if err := tx.QueryRow(ctx, ins,
		newID, tenantID, driverID, yearMonth, amount, notes, createdBy,
	).Scan(&createdAt); err != nil {
		if isUniqueViolation(err) {
			return nil, &domain.MonthlyCostDuplicateActiveError{}
		}
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &domain.DriverMonthlyCost{
		ID:             newID,
		TenantID:       tenantID,
		DriverID:       driverID,
		YearMonth:      yearMonth,
		Amount:         amount,
		Notes:          notes,
		CreatedBy:      createdBy,
		CreatedAt:      createdAt,
		SupersededByID: nil,
	}, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanDriverRow(row rowScanner) (*domain.Driver, error) {
	var d domain.Driver
	var doc, cnhNum, email, phone, st, num, neigh, city, state, notes *string
	var cnhExpiry *time.Time
	var baseLat, baseLng *float64
	var status string
	if err := row.Scan(
		&d.ID, &d.TenantID, &d.UserID, &d.Name, &doc, &cnhNum, &cnhExpiry,
		&email, &phone, &st, &num, &neigh, &city, &state, &baseLat, &baseLng,
		&status, &notes, &d.CreatedAt, &d.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &domain.DriverNotFoundError{}
		}
		return nil, err
	}
	d.Document = doc
	d.CNHNumber = cnhNum
	d.CNHExpiry = cnhExpiry
	d.Email = email
	d.Phone = phone
	d.AddressStreet = st
	d.AddressNumber = num
	d.AddressNeighborhood = neigh
	d.AddressCity = city
	d.AddressState = state
	d.BaseLat = baseLat
	d.BaseLng = baseLng
	d.Status = domain.DriverStatus(status)
	d.Notes = notes
	return &d, nil
}

func scanMonthlyCostRow(row rowScanner) (*domain.DriverMonthlyCost, error) {
	var c domain.DriverMonthlyCost
	var notes *string
	var sup *uuid.UUID
	if err := row.Scan(
		&c.ID, &c.TenantID, &c.DriverID, &c.YearMonth, &c.Amount, &notes,
		&c.CreatedBy, &c.CreatedAt, &sup,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &domain.MonthlyCostNotFoundError{}
		}
		return nil, err
	}
	c.Notes = notes
	c.SupersededByID = sup
	return &c, nil
}

// ResolveTenantDocumentCode returns tenants.document (CNPJ) for driver_credentials.tenant_code.
func (r *RepositoryPostgres) ResolveTenantDocumentCode(ctx context.Context, tenantID uuid.UUID) (string, error) {
	const q = `SELECT document FROM tenants WHERE id = $1`
	var doc string
	if err := r.db.QueryRow(ctx, q, tenantID).Scan(&doc); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", fmt.Errorf("tenant not found")
		}
		return "", err
	}
	return doc, nil
}

var (
	_ domain.DriverRepository            = (*RepositoryPostgres)(nil)
	_ domain.DriverMonthlyCostRepository = (*RepositoryPostgres)(nil)
)
