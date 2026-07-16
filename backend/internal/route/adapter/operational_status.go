// Package adapter implements cross-context ports owned by other bounded contexts (DIP).
package adapter

import (
	"context"

	"github.com/google/uuid"

	clientdomain "github.com/FlavioVilaca/tracking/internal/client/domain"
	"github.com/FlavioVilaca/tracking/internal/route/application"
	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// OperationalStatusAdapter implements clientdomain.RouteOperationalStatusPort (module 03).
type OperationalStatusAdapter struct {
	uc *application.MarkRouteOperationalStatusUseCase
}

// NewOperationalStatusAdapter wires the mark use case as the M03 port implementation.
func NewOperationalStatusAdapter(uc *application.MarkRouteOperationalStatusUseCase) *OperationalStatusAdapter {
	return &OperationalStatusAdapter{uc: uc}
}

// SetOperationalStatus maps M03 statuses onto routes.operational_status.
func (a *OperationalStatusAdapter) SetOperationalStatus(
	ctx context.Context,
	tenantID, routeID uuid.UUID,
	status clientdomain.RouteOperationalStatus,
) error {
	if !status.Valid() {
		return &domain.ValidationError{Field: "operational_status", Rule: "invalid", Message: "invalid operational status"}
	}
	target := domain.OperationalStatus(status)
	return a.uc.Execute(ctx, application.MarkOperationalInput{
		TenantID: tenantID,
		RouteID:  routeID,
		Target:   target,
	})
}

var _ clientdomain.RouteOperationalStatusPort = (*OperationalStatusAdapter)(nil)
