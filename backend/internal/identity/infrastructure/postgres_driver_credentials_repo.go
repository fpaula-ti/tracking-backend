package infrastructure

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/identity/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/database"
)

type DriverCredentialsRepositoryPostgres struct {
	db *pgxpool.Pool
}

func NewDriverCredentialsRepository(db *pgxpool.Pool) *DriverCredentialsRepositoryPostgres {
	return &DriverCredentialsRepositoryPostgres{db: db}
}

func (r *DriverCredentialsRepositoryPostgres) exec(ctx context.Context) database.DBTX {
	return database.Executor(ctx, r.db)
}

func (r *DriverCredentialsRepositoryPostgres) Create(ctx context.Context, dc *domain.DriverCredentials) error {
	const q = `
		INSERT INTO driver_credentials (id, user_id, tenant_id, tenant_code, personal_code, password_hash, temp_password)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING created_at, updated_at`

	return r.exec(ctx).QueryRow(ctx, q,
		dc.ID, dc.UserID, dc.TenantID, dc.TenantCode, dc.PersonalCode, dc.PasswordHash, dc.TempPassword,
	).Scan(&dc.CreatedAt, &dc.UpdatedAt)
}

func (r *DriverCredentialsRepositoryPostgres) GetByLogin(ctx context.Context, tenantCode, personalCode string) (*domain.DriverCredentials, error) {
	const q = `
		SELECT id, user_id, tenant_id, tenant_code, personal_code, password_hash,
		       temp_password, failed_attempts, locked_until, created_at, updated_at
		FROM driver_credentials
		WHERE tenant_code = $1 AND personal_code = $2`

	return r.scan(r.exec(ctx).QueryRow(ctx, q, tenantCode, personalCode))
}

func (r *DriverCredentialsRepositoryPostgres) GetByUserID(ctx context.Context, userID uuid.UUID) (*domain.DriverCredentials, error) {
	const q = `
		SELECT id, user_id, tenant_id, tenant_code, personal_code, password_hash,
		       temp_password, failed_attempts, locked_until, created_at, updated_at
		FROM driver_credentials
		WHERE user_id = $1`

	return r.scanByUserID(r.exec(ctx).QueryRow(ctx, q, userID))
}

func (r *DriverCredentialsRepositoryPostgres) scanByUserID(row pgx.Row) (*domain.DriverCredentials, error) {
	var dc domain.DriverCredentials
	if err := row.Scan(
		&dc.ID, &dc.UserID, &dc.TenantID, &dc.TenantCode, &dc.PersonalCode,
		&dc.PasswordHash, &dc.TempPassword, &dc.FailedAttempts, &dc.LockedUntil,
		&dc.CreatedAt, &dc.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrDriverCredentialsNotFound
		}
		return nil, err
	}
	return &dc, nil
}

func (r *DriverCredentialsRepositoryPostgres) IncrementFailedAttempts(ctx context.Context, id uuid.UUID) (int, error) {
	const q = `
		UPDATE driver_credentials
		SET failed_attempts = failed_attempts + 1, updated_at = now()
		WHERE id = $1
		RETURNING failed_attempts`

	var attempts int
	if err := r.exec(ctx).QueryRow(ctx, q, id).Scan(&attempts); err != nil {
		return 0, err
	}
	return attempts, nil
}

func (r *DriverCredentialsRepositoryPostgres) SetLocked(ctx context.Context, id uuid.UUID, until *time.Time) error {
	const q = `UPDATE driver_credentials SET locked_until = $2, updated_at = now() WHERE id = $1`
	_, err := r.exec(ctx).Exec(ctx, q, id, until)
	return err
}

func (r *DriverCredentialsRepositoryPostgres) ResetFailedAttempts(ctx context.Context, id uuid.UUID) error {
	const q = `UPDATE driver_credentials SET failed_attempts = 0, locked_until = NULL, updated_at = now() WHERE id = $1`
	_, err := r.exec(ctx).Exec(ctx, q, id)
	return err
}

func (r *DriverCredentialsRepositoryPostgres) UpdatePassword(ctx context.Context, id uuid.UUID, hash string, tempPassword bool) error {
	const q = `UPDATE driver_credentials SET password_hash = $2, temp_password = $3, updated_at = now() WHERE id = $1`
	_, err := r.exec(ctx).Exec(ctx, q, id, hash, tempPassword)
	return err
}

func (r *DriverCredentialsRepositoryPostgres) PersonalCodeTaken(ctx context.Context, tenantCode, personalCode string) (bool, error) {
	const q = `SELECT EXISTS(SELECT 1 FROM driver_credentials WHERE tenant_code = $1 AND personal_code = $2)`
	var ok bool
	if err := r.exec(ctx).QueryRow(ctx, q, tenantCode, personalCode).Scan(&ok); err != nil {
		return false, err
	}
	return ok, nil
}

func (r *DriverCredentialsRepositoryPostgres) UpdatePersonalCode(ctx context.Context, userID uuid.UUID, personalCode string) error {
	const q = `UPDATE driver_credentials SET personal_code = $2, updated_at = now() WHERE user_id = $1`
	cmd, err := r.exec(ctx).Exec(ctx, q, userID, personalCode)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return domain.ErrDriverCredentialsNotFound
	}
	return nil
}

func (r *DriverCredentialsRepositoryPostgres) scan(row pgx.Row) (*domain.DriverCredentials, error) {
	var dc domain.DriverCredentials
	if err := row.Scan(
		&dc.ID, &dc.UserID, &dc.TenantID, &dc.TenantCode, &dc.PersonalCode,
		&dc.PasswordHash, &dc.TempPassword, &dc.FailedAttempts, &dc.LockedUntil,
		&dc.CreatedAt, &dc.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrInvalidCredentials
		}
		return nil, err
	}
	return &dc, nil
}
