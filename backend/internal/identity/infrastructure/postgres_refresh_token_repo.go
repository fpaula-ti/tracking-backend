package infrastructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/identity/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/database"
)

type RefreshTokenRepositoryPostgres struct {
	db *pgxpool.Pool
}

func NewRefreshTokenRepository(db *pgxpool.Pool) *RefreshTokenRepositoryPostgres {
	return &RefreshTokenRepositoryPostgres{db: db}
}

func (r *RefreshTokenRepositoryPostgres) exec(ctx context.Context) database.DBTX {
	return database.Executor(ctx, r.db)
}

func (r *RefreshTokenRepositoryPostgres) Create(ctx context.Context, t *domain.RefreshToken) error {
	const q = `
		INSERT INTO refresh_tokens (id, user_id, token_hash, role, expires_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING created_at`

	return r.exec(ctx).QueryRow(ctx, q,
		t.ID, t.UserID, t.TokenHash, t.Role, t.ExpiresAt,
	).Scan(&t.CreatedAt)
}

func (r *RefreshTokenRepositoryPostgres) GetByHash(ctx context.Context, hash string) (*domain.RefreshToken, error) {
	const q = `
		SELECT id, user_id, token_hash, role, expires_at, created_at, revoked_at
		FROM refresh_tokens
		WHERE token_hash = $1`

	var rt domain.RefreshToken
	if err := r.exec(ctx).QueryRow(ctx, q, hash).Scan(
		&rt.ID, &rt.UserID, &rt.TokenHash, &rt.Role, &rt.ExpiresAt, &rt.CreatedAt, &rt.RevokedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrTokenInvalid
		}
		return nil, err
	}
	return &rt, nil
}

// RevokeAllForUser implements RN-02.7: one active refresh session per user.
func (r *RefreshTokenRepositoryPostgres) RevokeAllForUser(ctx context.Context, userID uuid.UUID) error {
	const q = `UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`
	_, err := r.exec(ctx).Exec(ctx, q, userID)
	return err
}

func (r *RefreshTokenRepositoryPostgres) Revoke(ctx context.Context, id uuid.UUID) error {
	const q = `UPDATE refresh_tokens SET revoked_at = now() WHERE id = $1`
	_, err := r.exec(ctx).Exec(ctx, q, id)
	return err
}
