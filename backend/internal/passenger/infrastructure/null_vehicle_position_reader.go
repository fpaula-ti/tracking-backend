package infrastructure

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// NullVehiclePositionReader always returns no position (tests without live GPS seed).
type NullVehiclePositionReader struct{}

func (NullVehiclePositionReader) GetLastPosition(context.Context, uuid.UUID, uuid.UUID) (*domain.VehiclePositionSnapshot, error) {
	return nil, nil
}

var _ domain.VehiclePositionReader = NullVehiclePositionReader{}
