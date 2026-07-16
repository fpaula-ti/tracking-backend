package infrastructure

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/FlavioVilaca/tracking/internal/identity/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/database"
)

type PassengerActivationRepositoryPostgres struct {
	db *pgxpool.Pool
}

func NewPassengerActivationRepository(db *pgxpool.Pool) *PassengerActivationRepositoryPostgres {
	return &PassengerActivationRepositoryPostgres{db: db}
}

func (r *PassengerActivationRepositoryPostgres) exec(ctx context.Context) database.DBTX {
	return database.Executor(ctx, r.db)
}

func (r *PassengerActivationRepositoryPostgres) Create(ctx context.Context, pa *domain.PassengerActivation) error {
	const q = `
		INSERT INTO passenger_activations (id, user_id, tenant_id, activation_code_hash)
		VALUES ($1, $2, $3, $4)
		RETURNING created_at`

	return r.exec(ctx).QueryRow(ctx, q,
		pa.ID, pa.UserID, pa.TenantID, pa.ActivationCodeHash,
	).Scan(&pa.CreatedAt)
}

func (r *PassengerActivationRepositoryPostgres) GetByUserID(ctx context.Context, userID uuid.UUID) (*domain.PassengerActivation, error) {
	const q = `
		SELECT id, user_id, tenant_id, activation_code_hash, activated_at, created_at
		FROM passenger_activations
		WHERE user_id = $1`

	var pa domain.PassengerActivation
	if err := r.exec(ctx).QueryRow(ctx, q, userID).Scan(
		&pa.ID, &pa.UserID, &pa.TenantID, &pa.ActivationCodeHash, &pa.ActivatedAt, &pa.CreatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrUserNotFound
		}
		return nil, err
	}
	return &pa, nil
}

func (r *PassengerActivationRepositoryPostgres) FindByActivationCode(ctx context.Context, rawCode string) (*domain.PassengerActivation, error) {
	const q = `
		SELECT id, user_id, tenant_id, activation_code_hash, activated_at, created_at
		FROM passenger_activations
		WHERE activation_code_hash IS NOT NULL`

	rows, err := r.exec(ctx).Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	code := strings.ToUpper(strings.TrimSpace(rawCode))
	for rows.Next() {
		var pa domain.PassengerActivation
		if err := rows.Scan(
			&pa.ID, &pa.UserID, &pa.TenantID, &pa.ActivationCodeHash, &pa.ActivatedAt, &pa.CreatedAt,
		); err != nil {
			return nil, err
		}
		if pa.ActivationCodeHash == nil {
			continue
		}
		if err := bcrypt.CompareHashAndPassword([]byte(*pa.ActivationCodeHash), []byte(code)); err != nil {
			continue
		}
		return &pa, nil
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return nil, domain.ErrInvalidActivationCode
}

func (r *PassengerActivationRepositoryPostgres) Activate(ctx context.Context, userID uuid.UUID) error {
	const q = `UPDATE passenger_activations SET activation_code_hash = NULL, activated_at = now() WHERE user_id = $1`
	_, err := r.exec(ctx).Exec(ctx, q, userID)
	return err
}

func (r *PassengerActivationRepositoryPostgres) SetActivationCode(ctx context.Context, userID uuid.UUID, codeHash string) error {
	const q = `UPDATE passenger_activations SET activation_code_hash = $2 WHERE user_id = $1`
	_, err := r.exec(ctx).Exec(ctx, q, userID, codeHash)
	return err
}
