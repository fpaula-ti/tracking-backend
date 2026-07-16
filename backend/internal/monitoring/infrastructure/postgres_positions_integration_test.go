//go:build integration

package infrastructure

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestPostgresPositionCache_GetLastPositions(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	tenantID, vehicleID, journeyID := uuid.New(), uuid.New(), uuid.New()
	otherVehicle := uuid.New()
	recAt := time.Date(2026, 6, 5, 12, 0, 0, 0, time.UTC)

	_, err := pool.Exec(ctx, `
INSERT INTO vehicle_live_position (tenant_id, vehicle_id, journey_id, recorded_at, received_at, lat, lng, speed_kmh)
VALUES ($1, $2, $3, $4, $4, -23.55, -46.63, 30)`,
		tenantID, vehicleID, journeyID, recAt)
	require.NoError(t, err)

	cache := NewPostgresPositionCache(pool)
	out, err := cache.GetLastPositions(ctx, tenantID, []uuid.UUID{vehicleID, otherVehicle})
	require.NoError(t, err)
	require.Len(t, out, 1)
	pos, ok := out[vehicleID]
	require.True(t, ok)
	require.InDelta(t, -23.55, pos.Lat, 0.001)
	require.NotNil(t, pos.SpeedKmh)
	require.InDelta(t, 30, *pos.SpeedKmh, 0.001)
}
