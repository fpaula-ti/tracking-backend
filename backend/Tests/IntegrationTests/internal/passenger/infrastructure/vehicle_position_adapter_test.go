package infrastructure_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	mdomain "github.com/FlavioVilaca/tracking/internal/monitoring/domain"
	passengerinfra "github.com/FlavioVilaca/tracking/internal/passenger/infrastructure"
)

type fakePositionCache struct {
	positions map[uuid.UUID]mdomain.LastKnownPosition
	err       error
}

func (f *fakePositionCache) GetLastPositions(_ context.Context, _ uuid.UUID, vehicleIDs []uuid.UUID) (map[uuid.UUID]mdomain.LastKnownPosition, error) {
	if f.err != nil {
		return nil, f.err
	}
	out := make(map[uuid.UUID]mdomain.LastKnownPosition, len(vehicleIDs))
	for _, id := range vehicleIDs {
		if p, ok := f.positions[id]; ok {
			out[id] = p
		}
	}
	return out, nil
}

func TestVehiclePositionReaderAdapter_ReturnsSnapshot(t *testing.T) {
	t.Parallel()
	vid := uuid.New()
	tenantID := uuid.New()
	now := time.Now().UTC()
	speed := 42.0
	cache := &fakePositionCache{positions: map[uuid.UUID]mdomain.LastKnownPosition{
		vid: {Lat: -23.5, Lng: -46.6, RecordedAt: now, SpeedKmh: &speed},
	}}
	reader := passengerinfra.NewVehiclePositionReader(cache)
	got, err := reader.GetLastPosition(context.Background(), tenantID, vid)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.InDelta(t, -23.5, got.Lat, 1e-6)
	assert.InDelta(t, 42.0, *got.SpeedKmh, 1e-6)
}

func TestVehiclePositionReaderAdapter_MissingVehicle(t *testing.T) {
	t.Parallel()
	reader := passengerinfra.NewVehiclePositionReader(&fakePositionCache{positions: map[uuid.UUID]mdomain.LastKnownPosition{}})
	got, err := reader.GetLastPosition(context.Background(), uuid.New(), uuid.New())
	require.NoError(t, err)
	assert.Nil(t, got)
}
