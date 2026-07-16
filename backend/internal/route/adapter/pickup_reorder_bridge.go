package adapter

import (
	"context"

	"github.com/google/uuid"

	passengerapp "github.com/FlavioVilaca/tracking/internal/passenger/application"
	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// PickupReorderBridge adapts passenger ReorderPickupPointsUseCase to route.domain.PickupSequenceReorderer.
type PickupReorderBridge struct {
	Inner *passengerapp.ReorderPickupPointsUseCase
}

// ReorderPickupPointsForRoute implements domain.PickupSequenceReorderer.
func (b *PickupReorderBridge) ReorderPickupPointsForRoute(ctx context.Context, tenantID, routeID uuid.UUID, orderedPickupPointIDs []uuid.UUID) error {
	if b.Inner == nil {
		return &domain.ValidationError{Field: "reorder", Rule: "missing", Message: "pickup reorder adapter not configured"}
	}
	_, err := b.Inner.Execute(ctx, tenantID, routeID, orderedPickupPointIDs)
	return err
}

var _ domain.PickupSequenceReorderer = (*PickupReorderBridge)(nil)
