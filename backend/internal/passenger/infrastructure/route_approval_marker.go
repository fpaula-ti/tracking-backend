package infrastructure

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// RouteApprovalMarkerPostgres sets routes.approval_status for module 08 re-approval flows.
type RouteApprovalMarkerPostgres struct{ db *pgxpool.Pool }

// NewRouteApprovalMarker constructs the adapter.
func NewRouteApprovalMarker(db *pgxpool.Pool) *RouteApprovalMarkerPostgres {
	return &RouteApprovalMarkerPostgres{db: db}
}

// MarkRouteAwaitingApproval implements domain.RouteApprovalMarker.
func (m *RouteApprovalMarkerPostgres) MarkRouteAwaitingApproval(ctx context.Context, tenantID, routeID uuid.UUID) error {
	const q = `
		UPDATE routes SET approval_status = 'awaiting_approval', updated_at = now()
		WHERE tenant_id = $1 AND id = $2`
	_, err := m.db.Exec(ctx, q, tenantID, routeID)
	return err
}

var _ domain.RouteApprovalMarker = (*RouteApprovalMarkerPostgres)(nil)
