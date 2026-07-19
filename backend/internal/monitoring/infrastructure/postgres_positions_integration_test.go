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

func TestPostgresPositionCache_emptyVehicleList(t *testing.T) {
	pool := requireSharedPool(t)
	cache := NewPostgresPositionCache(pool)
	out, err := cache.GetLastPositions(context.Background(), uuid.New(), nil)
	require.NoError(t, err)
	require.Empty(t, out)
}

func TestPostgresPositionCache_withRouteExecutionAndHeading(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	tenantID, vehicleID, journeyID, execID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	recAt := time.Date(2026, 6, 5, 13, 0, 0, 0, time.UTC)
	heading := 180.0

	_, err := pool.Exec(ctx, `
INSERT INTO vehicle_live_position (tenant_id, vehicle_id, journey_id, route_execution_id, recorded_at, received_at, lat, lng, speed_kmh, heading)
VALUES ($1, $2, $3, $4, $5, $5, -23.56, -46.64, 25, $6)`,
		tenantID, vehicleID, journeyID, execID, recAt, heading)
	require.NoError(t, err)

	cache := NewPostgresPositionCache(pool)
	out, err := cache.GetLastPositions(ctx, tenantID, []uuid.UUID{vehicleID})
	require.NoError(t, err)
	require.Len(t, out, 1)
	pos := out[vehicleID]
	require.NotNil(t, pos.RouteExecutionIDStr)
	require.Equal(t, execID.String(), *pos.RouteExecutionIDStr)
	require.NotNil(t, pos.Heading)
	require.InDelta(t, heading, *pos.Heading, 0.001)
}
