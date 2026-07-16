package infrastructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// ActivationPendingReaderPostgres implements domain.ActivationPendingReader.
type ActivationPendingReaderPostgres struct{ db *pgxpool.Pool }

func NewActivationPendingReader(db *pgxpool.Pool) *ActivationPendingReaderPostgres {
	return &ActivationPendingReaderPostgres{db: db}
}

func (r *ActivationPendingReaderPostgres) HasPendingActivation(ctx context.Context, userID uuid.UUID) (bool, error) {
	const q = `
		SELECT activation_code_hash IS NOT NULL
		FROM passenger_activations WHERE user_id = $1`
	var pending bool
	if err := r.db.QueryRow(ctx, q, userID).Scan(&pending); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return pending, nil
}

var _ domain.ActivationPendingReader = (*ActivationPendingReaderPostgres)(nil)
