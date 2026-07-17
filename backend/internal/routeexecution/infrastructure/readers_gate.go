package infrastructure

import (
	"context"

	"github.com/google/uuid"

	routedomain "github.com/FlavioVilaca/tracking/internal/route/domain"
	routeinfra "github.com/FlavioVilaca/tracking/internal/route/infrastructure"
	rexecapp "github.com/FlavioVilaca/tracking/internal/routeexecution/application"
	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

type routeOperabilityGate struct {
	routes     *routeinfra.RepositoryPostgres
	tenantDest *routeinfra.TenantDestinationReaderPostgres
	start      *rexecapp.StartRouteExecutionUseCase
}

// NewRouteOperabilityGate wires module 08 route aggregates with precondition checks for execution starts.
func NewRouteOperabilityGate(
	routes *routeinfra.RepositoryPostgres,
	tenantDest *routeinfra.TenantDestinationReaderPostgres,
	start *rexecapp.StartRouteExecutionUseCase,
) rexecd.RouteOperabilityGate {
	return &routeOperabilityGate{routes: routes, tenantDest: tenantDest, start: start}
}

func (g *routeOperabilityGate) AssertOperableForExecutionStart(ctx context.Context, tenantID, routeID uuid.UUID) error {
	rt, err := g.routes.GetByID(ctx, tenantID, routeID)
	if err != nil {
		return err
	}
	_, tenantStatus, err := g.tenantDest.GetSlugAndStatus(ctx, tenantID)
	if err != nil {
		return err
	}
	return g.start.Execute(routeOperabilityInput(rt, tenantStatus))
}

func routeOperabilityInput(rt *routedomain.Route, tenantStatus string) rexecapp.RouteOperabilityInput {
	if rt == nil {
		return rexecapp.RouteOperabilityInput{}
	}
	return rexecapp.RouteOperabilityInput{
		Exists:            true,
		ApprovalStatus:    string(rt.ApprovalStatus),
		Status:            string(rt.Status),
		OperationalStatus: string(rt.OperationalStatus),
		ClientStatus:      tenantStatus,
	}
}
