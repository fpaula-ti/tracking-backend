//go:build integration

package infrastructure

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
	tdomain "github.com/FlavioVilaca/tracking/internal/telemetry/domain"
)

func TestPostgresTrailQueryReader_ListTrailPoints(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	tenantID, vehicleID, journeyID := uuid.New(), uuid.New(), uuid.New()
	t0 := time.Now().UTC().Add(-10 * time.Minute).Truncate(time.Second)
	t1 := t0.Add(5 * time.Minute)

	trail := NewPostgresTelemetryTrailStore(pool)
	acc := 12.5
	speed := 40.0
	heading := 90.0
	require.NoError(t, trail.AppendBatch(ctx, tenantID, vehicleID, journeyID, []tdomain.TelemetryPoint{
		{RecordedAt: t0, Lat: -23.55, Lng: -46.63, AccuracyM: &acc, SpeedKmh: &speed, Heading: &heading},
		{RecordedAt: t1, Lat: -23.56, Lng: -46.64},
	}, []time.Time{t0, t1}))

	reader := NewPostgresTrailQueryReader(pool)
	pts, err := reader.ListTrailPoints(ctx, tenantID, vehicleID, t0.Add(-time.Minute), t1.Add(time.Minute))
	require.NoError(t, err)
	require.Len(t, pts, 2)
	require.NotNil(t, pts[0].AccuracyM)
	require.InDelta(t, acc, *pts[0].AccuracyM, 0.001)
}

func TestPostgresExecutionContextAdapter_windows(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()

	tenantID := testfixtures.SeedTenant(t, pool, "ctx-adapt", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("CTX"), 40, "active")
	driverID := testfixtures.SeedDriver(t, pool, tenantID, userID, "active")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, vehicleID, driverID)

	journeyID := uuid.New()
	execID := uuid.New()
	t0 := time.Date(2026, 7, 5, 8, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Hour)
	estKm := 12.5

	_, err := pool.Exec(ctx, `
INSERT INTO driver_journeys (id, tenant_id, driver_id, operational_date, status, started_at, ended_at)
VALUES ($1,$2,$3,$4,'closed',$5,$6)`, journeyID, tenantID, driverID, t0.Format("2006-01-02"), t0, t1)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
UPDATE routes SET estimated_distance_km = $1 WHERE id = $2 AND tenant_id = $3`, estKm, routeID, tenantID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
INSERT INTO route_executions (
    id, tenant_id, journey_id, route_id, operational_date, direction,
    effective_vehicle_id, effective_driver_id, status, started_at, ended_at
) VALUES ($1,$2,$3,$4,$5,'outbound',$6,$7,'completed',$8,$9)`,
		execID, tenantID, journeyID, routeID, t0.Format("2006-01-02"), vehicleID, driverID, t0, t1)
	require.NoError(t, err)

	adapter := NewPostgresExecutionContextAdapter(pool)
	win, err := adapter.GetExecutionTrailWindow(ctx, tenantID, execID)
	require.NoError(t, err)
	require.Equal(t, execID, win.RouteExecutionID)
	require.Equal(t, vehicleID, win.VehicleID)
	require.NotNil(t, win.EstimatedKm)
	require.InDelta(t, estKm, *win.EstimatedKm, 0.001)

	list, err := adapter.ListExecutionTrailWindowsForJourney(ctx, tenantID, journeyID)
	require.NoError(t, err)
	require.Len(t, list, 1)

	jWin, err := adapter.GetJourneyTrailWindow(ctx, tenantID, journeyID)
	require.NoError(t, err)
	require.Equal(t, journeyID, jWin.JourneyID)
	require.Equal(t, t0.UTC(), jWin.StartedAt)
	require.Equal(t, t1.UTC(), jWin.EndedAt)
}

func TestPostgresGpsMetricsStore_journeyAndFinalize(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()

	tenantID := testfixtures.SeedTenant(t, pool, "gps-store", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("GJS"), 40, "active")
	driverID := testfixtures.SeedDriver(t, pool, tenantID, userID, "active")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, vehicleID, driverID)

	journeyID := uuid.New()
	execID := uuid.New()
	t0 := time.Date(2026, 7, 6, 8, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Hour)
	_, err := pool.Exec(ctx, `
INSERT INTO driver_journeys (id, tenant_id, driver_id, operational_date, status, started_at, ended_at)
VALUES ($1,$2,$3,$4,'closed',$5,$6)`, journeyID, tenantID, driverID, t0.Format("2006-01-02"), t0, t1)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
INSERT INTO route_executions (
    id, tenant_id, journey_id, route_id, operational_date, direction,
    effective_vehicle_id, effective_driver_id, status, started_at, ended_at
) VALUES ($1,$2,$3,$4,$5,'outbound',$6,$7,'completed',$8,$9)`,
		execID, tenantID, journeyID, routeID, t0.Format("2006-01-02"), vehicleID, driverID, t0, t1)
	require.NoError(t, err)

	now := time.Now().UTC()
	useful := 8.5
	points := 42

	store := NewPostgresGpsMetricsStore(pool)
	require.NoError(t, store.UpsertRouteExecutionMetrics(ctx, tdomain.RouteExecutionGpsMetrics{
		RouteExecutionID: execID, TenantID: tenantID,
		UsefulKm: &useful, PointCount: &points, Quality: tdomain.GpsQualityGood,
		AlgorithmVersion: "v1", ComputedAt: &now,
	}))
	require.NoError(t, store.FinalizeRouteExecutionMetrics(ctx, tenantID, execID, now))

	got, err := store.GetRouteExecutionMetrics(ctx, tenantID, execID)
	require.NoError(t, err)
	require.NotNil(t, got.FinalizedAt)

	dead := 1.2
	require.NoError(t, store.UpsertJourneyVehicleMetrics(ctx, tdomain.JourneyVehicleGpsMetrics{
		TenantID: tenantID, JourneyID: journeyID, VehicleID: vehicleID,
		UsefulKm: useful, DeadKm: dead, PointCount: &points,
		Quality: tdomain.GpsQualityGood, AlgorithmVersion: "v1", ComputedAt: &now, FinalizedAt: &now,
	}))
	require.NoError(t, store.UpsertJourneyVehicleMetrics(ctx, tdomain.JourneyVehicleGpsMetrics{
		TenantID: tenantID, JourneyID: journeyID, VehicleID: vehicleID,
		UsefulKm: useful + 1, DeadKm: dead, Quality: tdomain.GpsQualitySparse,
		AlgorithmVersion: "v1", ComputedAt: &now, FinalizedAt: &now,
	}))
}

func TestPostgresTrailGapReader_lastRecordedAt(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	tenantID, vehicleID, journeyID := uuid.New(), uuid.New(), uuid.New()
	ts := time.Now().UTC().Add(-10 * time.Minute).Truncate(time.Second)

	gapReader := NewPostgresTrailGapReader(pool)
	none, err := gapReader.LastTrailRecordedAt(ctx, tenantID, vehicleID)
	require.NoError(t, err)
	require.Nil(t, none)

	trail := NewPostgresTelemetryTrailStore(pool)
	require.NoError(t, trail.AppendBatch(ctx, tenantID, vehicleID, journeyID,
		[]tdomain.TelemetryPoint{{RecordedAt: ts, Lat: 1, Lng: 2}},
		[]time.Time{ts}))

	last, err := gapReader.LastTrailRecordedAt(ctx, tenantID, vehicleID)
	require.NoError(t, err)
	require.NotNil(t, last)
	require.Equal(t, ts.UTC(), last.UTC())
}

func TestPostgresLivePositionStore_delete(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	tenantID, vehicleID, journeyID := uuid.New(), uuid.New(), uuid.New()
	ts := time.Date(2026, 7, 11, 9, 0, 0, 0, time.UTC)

	live := NewPostgresLivePositionStore(pool)
	ok, err := live.UpsertIfNewer(ctx, tenantID, vehicleID, journeyID,
		tdomain.TelemetryPoint{RecordedAt: ts, Lat: -23.5, Lng: -46.6}, ts, 0)
	require.NoError(t, err)
	require.True(t, ok)

	require.NoError(t, live.Delete(ctx, tenantID, vehicleID))

	var count int
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM vehicle_live_position WHERE tenant_id = $1 AND vehicle_id = $2`,
		tenantID, vehicleID).Scan(&count))
	require.Equal(t, 0, count)
}

func TestPartitionManager_runOnceAndDropEmpty(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()

	pm := NewPartitionManager(pool, 6)
	require.NoError(t, pm.RunOnce(ctx))

	oldRef := time.Date(2020, 1, 15, 0, 0, 0, 0, time.UTC)
	require.NoError(t, pm.EnsurePartitionFor(ctx, oldRef))
	require.NoError(t, pm.DropEmptyPartitions(ctx, time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)))
}

func TestPostgresTelemetryTrailStore_withRouteExecutionID(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	tenantID, vehicleID, journeyID, execID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	ts := time.Now().UTC().Add(-10 * time.Minute).Truncate(time.Second)

	trail := NewPostgresTelemetryTrailStore(pool)
	require.NoError(t, trail.AppendBatch(ctx, tenantID, vehicleID, journeyID, []tdomain.TelemetryPoint{
		{RecordedAt: ts, Lat: -23.55, Lng: -46.63, RouteExecutionID: &execID},
	}, []time.Time{ts}))

	var storedExec *uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `
SELECT route_execution_id FROM vehicle_telemetry_points
WHERE tenant_id = $1 AND vehicle_id = $2 LIMIT 1`, tenantID, vehicleID).Scan(&storedExec))
	require.NotNil(t, storedExec)
	require.Equal(t, execID, *storedExec)
}
