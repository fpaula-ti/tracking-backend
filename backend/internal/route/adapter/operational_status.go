// Package adapter implements cross-context ports owned by other bounded contexts (DIP).
package adapter

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/route/application"
	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// OperationalStatusAdapter implements domain.RouteOperationalStatusPort.
type OperationalStatusAdapter struct {
	uc *application.MarkRouteOperationalStatusUseCase
}

// NewOperationalStatusAdapter wires the mark use case as the port implementation.
func NewOperationalStatusAdapter(uc *application.MarkRouteOperationalStatusUseCase) *OperationalStatusAdapter {
	return &OperationalStatusAdapter{uc: uc}
}

// SetOperationalStatus maps statuses onto routes.operational_status.
func (a *OperationalStatusAdapter) SetOperationalStatus(
	ctx context.Context,
	tenantID, routeID uuid.UUID,
	status domain.RouteOperationalStatus,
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

var _ domain.RouteOperationalStatusPort = (*OperationalStatusAdapter)(nil)
