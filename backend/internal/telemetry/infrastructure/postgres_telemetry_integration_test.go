//go:build integration

package infrastructure

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	tdomain "github.com/FlavioVilaca/tracking/internal/telemetry/domain"
)

func TestPostgresLivePosition_UpsertIfNewer_GapEnforced(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	tenantID, vehicleID, journeyID := uuid.New(), uuid.New(), uuid.New()

	store := NewPostgresLivePositionStore(pool)
	t0 := time.Date(2026, 6, 5, 10, 0, 0, 0, time.UTC)
	pt := func(ts time.Time) tdomain.TelemetryPoint {
		return tdomain.TelemetryPoint{RecordedAt: ts, Lat: -23.55, Lng: -46.63}
	}

	ok, err := store.UpsertIfNewer(ctx, tenantID, vehicleID, journeyID, pt(t0), t0, 9*time.Second)
	require.NoError(t, err)
	require.True(t, ok)

	ok, err = store.UpsertIfNewer(ctx, tenantID, vehicleID, journeyID, pt(t0.Add(500*time.Millisecond)), t0, 9*time.Second)
	require.NoError(t, err)
	require.False(t, ok)

	ok, err = store.UpsertIfNewer(ctx, tenantID, vehicleID, journeyID, pt(t0.Add(10*time.Second)), t0, 9*time.Second)
	require.NoError(t, err)
	require.True(t, ok)
}

func TestPostgresTelemetryTrail_AppendBatch(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	tenantID, vehicleID, journeyID := uuid.New(), uuid.New(), uuid.New()

	live := NewPostgresLivePositionStore(pool)
	trail := NewPostgresTelemetryTrailStore(pool)
	t0 := time.Date(2026, 6, 5, 11, 0, 0, 0, time.UTC)
	pt := tdomain.TelemetryPoint{RecordedAt: t0, Lat: 1, Lng: 2}

	ok, err := live.UpsertIfNewer(ctx, tenantID, vehicleID, journeyID, pt, t0, 9*time.Second)
	require.NoError(t, err)
	require.True(t, ok)

	err = trail.AppendBatch(ctx, tenantID, vehicleID, journeyID, []tdomain.TelemetryPoint{pt}, []time.Time{t0})
	require.NoError(t, err)

	var count int
	err = pool.QueryRow(ctx, `
SELECT COUNT(*) FROM vehicle_telemetry_points
WHERE tenant_id = $1 AND vehicle_id = $2`, tenantID, vehicleID).Scan(&count)
	require.NoError(t, err)
	require.Equal(t, 1, count)
}
