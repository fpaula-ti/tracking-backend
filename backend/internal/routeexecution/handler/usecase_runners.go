package handler

import (
	"context"
	"time"

	"github.com/google/uuid"

	rexecapp "github.com/FlavioVilaca/tracking/internal/routeexecution/application"
	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

// Use-case runners decouple HTTP handlers from concrete application structs so tests can stub Execute.

type GetActiveJourneyRunner interface {
	Execute(ctx context.Context, tenantID, driverID uuid.UUID) (*rexecd.DriverJourney, error)
}

type StartJourneyRunner interface {
	Execute(ctx context.Context, tenantID, driverID uuid.UUID, in rexecapp.StartJourneyInput) (*rexecd.DriverJourney, error)
}

type EndJourneyRunner interface {
	Execute(ctx context.Context, tenantID, driverID uuid.UUID, in rexecapp.EndJourneyInput) (*rexecd.DriverJourney, error)
}

type CreateRouteExecutionRunner interface {
	Execute(ctx context.Context, tenantID, actingUser uuid.UUID, in rexecapp.CreateRouteExecutionInput) (*rexecd.RouteExecution, error)
}

type PostExecutionEventRunner interface {
	Execute(ctx context.Context, tenantID, userID, routeExecID uuid.UUID, in rexecapp.PostExecutionEventInput) (*rexecd.ExecutionEvent, bool, *rexecd.RouteExecution, error)
}

type AssumeRouteExecutionRunner interface {
	Execute(ctx context.Context, tenantID, actingUser, originExecutionID uuid.UUID, in rexecapp.AssumeRouteExecutionInput) (*rexecd.RouteExecution, error)
}

type GetRouteExecutionDriverRunner interface {
	Execute(ctx context.Context, tenantID, userID, executionID uuid.UUID) (*rexecd.RouteExecution, error)
}

type GetRouteExecutionAdminRunner interface {
	Execute(ctx context.Context, tenantID, executionID uuid.UUID) (*rexecd.RouteExecution, error)
}

type ListMyRouteExecutionsRunner interface {
	Execute(ctx context.Context, tenantID, userID uuid.UUID, operationalDate time.Time) ([]rexecd.RouteExecution, error)
}

type ListRouteExecutionsAdminRunner interface {
	Execute(ctx context.Context, f rexecd.ExecutionListFilter) ([]rexecd.RouteExecution, int, error)
}

type PatchRouteExecutionRunner interface {
	Execute(ctx context.Context, tenantID, executionID uuid.UUID, in rexecapp.PatchRouteExecutionInput) (*rexecd.RouteExecution, error)
}

// GetDriverRouteOperationalViewRunner loads route execution + published geometry + stops + passengers for driver UI.
type GetDriverRouteOperationalViewRunner interface {
	Execute(ctx context.Context, tenantID, userID, executionID uuid.UUID) (*rexecapp.DriverRouteOperationalView, error)
}
