package infrastructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// RouteExecutionReaderPostgres implements domain.RouteExecutionReader against route_executions.
type RouteExecutionReaderPostgres struct{ db *pgxpool.Pool }

// NewRouteExecutionReader constructs a RouteExecutionReaderPostgres.
func NewRouteExecutionReader(db *pgxpool.Pool) *RouteExecutionReaderPostgres {
	return &RouteExecutionReaderPostgres{db: db}
}

// HasInProgress reports whether the route has at least one non-terminal execution.
func (r *RouteExecutionReaderPostgres) HasInProgress(ctx context.Context, tenantID, routeID uuid.UUID) (bool, error) {
	const q = `
		SELECT EXISTS(
			SELECT 1 FROM route_executions
			WHERE tenant_id = $1 AND route_id = $2
			  AND status NOT IN ('completed', 'cancelled')
		)`
	var ok bool
	err := r.db.QueryRow(ctx, q, tenantID, routeID).Scan(&ok)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgUndefinedTable {
			return false, nil
		}
		return false, err
	}
	return ok, nil
}

var _ domain.RouteExecutionReader = (*RouteExecutionReaderPostgres)(nil)
