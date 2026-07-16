package domain

import (
	"context"

	"github.com/google/uuid"
)

// RouteApprovalMarker marks a route as needing human re-approval after passenger composition changes (module 08).
type RouteApprovalMarker interface {
	MarkRouteAwaitingApproval(ctx context.Context, tenantID, routeID uuid.UUID) error
}
