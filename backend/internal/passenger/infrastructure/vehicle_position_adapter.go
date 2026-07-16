package infrastructure

import (
	"context"

	"github.com/google/uuid"

	mdomain "github.com/FlavioVilaca/tracking/internal/monitoring/domain"
	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// VehiclePositionReaderAdapter wraps monitoring PositionCache for passenger route-status.
type VehiclePositionReaderAdapter struct {
	cache mdomain.PositionCache
}

func NewVehiclePositionReader(cache mdomain.PositionCache) *VehiclePositionReaderAdapter {
	return &VehiclePositionReaderAdapter{cache: cache}
}

func (a *VehiclePositionReaderAdapter) GetLastPosition(
	ctx context.Context, tenantID, vehicleID uuid.UUID,
) (*domain.VehiclePositionSnapshot, error) {
	positions, err := a.cache.GetLastPositions(ctx, tenantID, []uuid.UUID{vehicleID})
	if err != nil {
		return nil, err
	}
	pos, ok := positions[vehicleID]
	if !ok {
		return nil, nil
	}
	return &domain.VehiclePositionSnapshot{
		Lat:        pos.Lat,
		Lng:        pos.Lng,
		RecordedAt: pos.RecordedAt,
		SpeedKmh:   pos.SpeedKmh,
	}, nil
}

var _ domain.VehiclePositionReader = (*VehiclePositionReaderAdapter)(nil)
