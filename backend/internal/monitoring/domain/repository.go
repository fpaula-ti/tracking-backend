package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// LiveReader reads executions + pickup grid for operational monitoring.
type LiveReader interface {
	ListExecutionRows(ctx context.Context, tenantID uuid.UUID, operationalDate time.Time, routeID *uuid.UUID) ([]ExecutionRow, error)
	RouteExists(ctx context.Context, tenantID uuid.UUID, routeID uuid.UUID) (bool, error)
	ListExecutionBoardRows(ctx context.Context, tenantID uuid.UUID, routeID uuid.UUID, operationalDate time.Time) ([]RouteBoardRow, error)
	GetTenantTimezone(ctx context.Context, tenantID uuid.UUID) (string, error)
	GetDefaultArrivalBufferMin(ctx context.Context, tenantID uuid.UUID) (int32, error)
}

// PositionCache reads last telemetry positions keyed by tenant + vehicle (module 11).
type PositionCache interface {
	GetLastPositions(ctx context.Context, tenantID uuid.UUID, vehicleIDs []uuid.UUID) (map[uuid.UUID]LastKnownPosition, error)
}
