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

// OfficeUserCredentialsRepositoryPostgres persists email/password credentials
// for office roles (tenant_admin, route_manager, finance, operations, viewer,
// platform_*). The query intentionally excludes driver/passenger roles so the
// endpoint cannot be used as a side-door for field users.
type OfficeUserCredentialsRepositoryPostgres struct {
	db *pgxpool.Pool
}

func NewOfficeUserCredentialsRepository(db *pgxpool.Pool) *OfficeUserCredentialsRepositoryPostgres {
	return &OfficeUserCredentialsRepositoryPostgres{db: db}
}

func (r *OfficeUserCredentialsRepositoryPostgres) exec(ctx context.Context) database.DBTX {
	return database.Executor(ctx, r.db)
}

func (r *OfficeUserCredentialsRepositoryPostgres) Create(ctx context.Context, oc *domain.OfficeUserCredentials) error {
	const q = `
		INSERT INTO office_user_credentials (id, user_id, password_hash, temp_password)
		VALUES ($1, $2, $3, $4)
		RETURNING created_at, updated_at`

	return r.exec(ctx).QueryRow(ctx, q,
		oc.ID, oc.UserID, oc.PasswordHash, oc.TempPassword,
	).Scan(&oc.CreatedAt, &oc.UpdatedAt)
}

func (r *OfficeUserCredentialsRepositoryPostgres) GetByEmail(ctx context.Context, email string) (*domain.OfficeUserCredentials, error) {
	const q = `
		SELECT ouc.id, ouc.user_id, u.tenant_id, u.status,
		       ouc.password_hash, ouc.temp_password, ouc.failed_attempts, ouc.locked_until,
		       ouc.created_at, ouc.updated_at
		FROM office_user_credentials ouc
		JOIN users u ON u.id = ouc.user_id
		WHERE lower(trim(both from u.email)) = lower(trim(both from $1::text))`

	var oc domain.OfficeUserCredentials
	var status string
	if err := r.exec(ctx).QueryRow(ctx, q, email).Scan(
		&oc.ID, &oc.UserID, &oc.TenantID, &status,
		&oc.PasswordHash, &oc.TempPassword, &oc.FailedAttempts, &oc.LockedUntil,
		&oc.CreatedAt, &oc.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrOfficeCredentialsNotFound
		}
		return nil, err
	}
	oc.UserStatus = domain.UserStatus(status)
	return &oc, nil
}

func (r *OfficeUserCredentialsRepositoryPostgres) GetByUserID(ctx context.Context, userID uuid.UUID) (*domain.OfficeUserCredentials, error) {
	const q = `
		SELECT ouc.id, ouc.user_id, u.tenant_id, u.status,
		       ouc.password_hash, ouc.temp_password, ouc.failed_attempts, ouc.locked_until,
		       ouc.created_at, ouc.updated_at
		FROM office_user_credentials ouc
		JOIN users u ON u.id = ouc.user_id
		WHERE ouc.user_id = $1`

	var oc domain.OfficeUserCredentials
	var status string
	if err := r.exec(ctx).QueryRow(ctx, q, userID).Scan(
		&oc.ID, &oc.UserID, &oc.TenantID, &status,
		&oc.PasswordHash, &oc.TempPassword, &oc.FailedAttempts, &oc.LockedUntil,
		&oc.CreatedAt, &oc.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrOfficeCredentialsNotFound
		}
		return nil, err
	}
	oc.UserStatus = domain.UserStatus(status)
	return &oc, nil
}

func (r *OfficeUserCredentialsRepositoryPostgres) ListOfficeRolesByUserID(ctx context.Context, userID uuid.UUID) ([]domain.OfficeRoleRef, error) {
	const q = `
		SELECT r.name, r.scope
		FROM user_roles ur
		JOIN roles r ON r.id = ur.role_id
		WHERE ur.user_id = $1
		  AND r.name <> 'driver'
		  AND r.name <> 'passenger'`

	rows, err := r.exec(ctx).Query(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.OfficeRoleRef
	for rows.Next() {
		var ref domain.OfficeRoleRef
		if err := rows.Scan(&ref.Name, &ref.Scope); err != nil {
			return nil, err
		}
		out = append(out, ref)
	}
	return out, rows.Err()
}

func (r *OfficeUserCredentialsRepositoryPostgres) IncrementFailedAttempts(ctx context.Context, id uuid.UUID) (int, error) {
	const q = `
		UPDATE office_user_credentials
		SET failed_attempts = failed_attempts + 1, updated_at = now()
		WHERE id = $1
		RETURNING failed_attempts`

	var attempts int
	if err := r.exec(ctx).QueryRow(ctx, q, id).Scan(&attempts); err != nil {
		return 0, err
	}
	return attempts, nil
}

func (r *OfficeUserCredentialsRepositoryPostgres) SetLocked(ctx context.Context, id uuid.UUID, until *time.Time) error {
	const q = `UPDATE office_user_credentials SET locked_until = $2, updated_at = now() WHERE id = $1`
	_, err := r.exec(ctx).Exec(ctx, q, id, until)
	return err
}

func (r *OfficeUserCredentialsRepositoryPostgres) ResetFailedAttempts(ctx context.Context, id uuid.UUID) error {
	const q = `UPDATE office_user_credentials SET failed_attempts = 0, locked_until = NULL, updated_at = now() WHERE id = $1`
	_, err := r.exec(ctx).Exec(ctx, q, id)
	return err
}

func (r *OfficeUserCredentialsRepositoryPostgres) UpdatePassword(ctx context.Context, id uuid.UUID, hash string, tempPassword bool) error {
	const q = `UPDATE office_user_credentials SET password_hash = $2, temp_password = $3, updated_at = now() WHERE id = $1`
	_, err := r.exec(ctx).Exec(ctx, q, id, hash, tempPassword)
	return err
}
