package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PgxTxManager is the pgx implementation of TxManager.
type PgxTxManager struct {
	pool *pgxpool.Pool
}

// NewPgxTxManager wires a TxManager backed by a pgx connection pool.
func NewPgxTxManager(pool *pgxpool.Pool) *PgxTxManager {
	return &PgxTxManager{pool: pool}
}

// WithTx opens a transaction, attaches it to ctx, and commits on success.
// If fn returns an error the transaction is rolled back and the error is
// returned unchanged. Panics inside fn are recovered and rethrown after
// rollback so callers do not observe a stuck connection.
func (m *PgxTxManager) WithTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if m == nil || m.pool == nil {
		return errors.New("database: PgxTxManager is not initialized")
	}

	tx, err := m.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}

	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	if err := fn(WithTx(ctx, tx)); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	committed = true
	return nil
}
