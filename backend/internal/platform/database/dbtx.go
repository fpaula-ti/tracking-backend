// Package database provides cross-cutting transaction management primitives
// shared across bounded contexts. Use cases depend on the TxManager port;
// repositories depend on DBTX so they can run transparently on a pool or a
// transaction attached to the request context.
package database

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DBTX is the subset of pgx used by repositories. Both *pgxpool.Pool and
// pgx.Tx satisfy this interface, which lets a single repository method work
// whether or not the caller opened a transaction.
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type txCtxKey struct{}

// WithTx returns a copy of ctx that carries tx. Repositories call Executor
// to read it back; use cases never manipulate this key directly.
func WithTx(ctx context.Context, tx DBTX) context.Context {
	return context.WithValue(ctx, txCtxKey{}, tx)
}

// Executor returns the DBTX stored in ctx, or fallback if none is set.
// Repositories should pass their pool as fallback so reads outside a
// transaction keep working.
func Executor(ctx context.Context, fallback DBTX) DBTX {
	if tx, ok := ctx.Value(txCtxKey{}).(DBTX); ok && tx != nil {
		return tx
	}
	return fallback
}
