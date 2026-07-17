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

const driverSelectColumns = `
	id, tenant_id, user_id, name, document, email, phone,
	base_lat, base_lng, status, created_at, updated_at`

// RepositoryPostgres implements domain.DriverRepository.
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
			id, tenant_id, user_id, name, document, email, phone, status
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, 'active'
		)
		RETURNING created_at, updated_at`
	var dCreated, dUpdated time.Time
	if err := tx.QueryRow(ctx, insertDriver,
		driverID, in.TenantID, userID, in.Name, in.Document, in.Email, in.Phone,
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
	const q = `SELECT` + driverSelectColumns + ` FROM drivers WHERE tenant_id = $1 AND id = $2`
	return scanDriverRow(r.db.QueryRow(ctx, q, tenantID, id))
}

func (r *RepositoryPostgres) GetByUserID(ctx context.Context, tenantID, userID uuid.UUID) (*domain.Driver, error) {
	const q = `SELECT` + driverSelectColumns + ` FROM drivers WHERE tenant_id = $1 AND user_id = $2`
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
	q := strings.TrimSpace(filter.Search)
	if q != "" {
		pat := "%" + q + "%"
		wheres += fmt.Sprintf(` AND (
			name ILIKE $%d OR document ILIKE $%d OR email ILIKE $%d
		)`, argPos, argPos, argPos)
		args = append(args, pat)
		argPos++
	}

	countQ := "SELECT COUNT(*)::int FROM drivers WHERE " + wheres
	var total int
	if err := r.db.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listQ := `SELECT` + driverSelectColumns + `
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
			email = $5,
			phone = $6,
			updated_at = now()
		WHERE tenant_id = $1 AND id = $2
		RETURNING updated_at`
	err := r.db.QueryRow(ctx, q,
		d.TenantID, d.ID, d.Name, d.Document, d.Email, d.Phone,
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

type rowScanner interface {
	Scan(dest ...any) error
}

func scanDriverRow(row rowScanner) (*domain.Driver, error) {
	var d domain.Driver
	var baseLat, baseLng *float64
	var status string
	if err := row.Scan(
		&d.ID, &d.TenantID, &d.UserID, &d.Name, &d.Document, &d.Email, &d.Phone,
		&baseLat, &baseLng, &status, &d.CreatedAt, &d.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &domain.DriverNotFoundError{}
		}
		return nil, err
	}
	d.BaseLat = baseLat
	d.BaseLng = baseLng
	d.Status = domain.DriverStatus(status)
	return &d, nil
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

var _ domain.DriverRepository = (*RepositoryPostgres)(nil)
