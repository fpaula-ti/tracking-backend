package database

import "context"

// TxManager runs fn inside a database transaction. Implementations must
// commit when fn returns nil and rollback otherwise. The ctx passed to fn
// carries the active transaction so repositories called through it execute
// on the same connection.
//
// Use cases depend on this port (not on the pgx adapter) to keep the
// application layer free of infrastructure imports.
type TxManager interface {
	WithTx(ctx context.Context, fn func(ctx context.Context) error) error
}
