//go:build integration

package infrastructure

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	telemetryapp "github.com/FlavioVilaca/tracking/internal/telemetry/application"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

func TestComputeRouteExecutionKm_integration(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()

	tenantID := testfixtures.SeedTenant(t, pool, "gps-km-tenant", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("GK"), 40, "active")
	driverID := testfixtures.SeedDriver(t, pool, tenantID, userID, "active")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID, driverID)

	journeyID := uuid.New()
	execID := uuid.New()
	t0 := time.Date(2026, 6, 10, 10, 0, 0, 0, time.UTC)
	t1 := t0.Add(30 * time.Minute)

	_, err := pool.Exec(ctx, `
INSERT INTO driver_journeys (id, tenant_id, driver_id, operational_date, status, started_at)
VALUES ($1,$2,$3,$4,'closed',$5)`, journeyID, tenantID, driverID, t0.Format("2006-01-02"), t0)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
INSERT INTO route_executions (
    id, tenant_id, journey_id, route_id, operational_date, direction,
    effective_vehicle_id, effective_driver_id, status, started_at, ended_at
) VALUES ($1,$2,$3,$4,$5,'outbound',$6,$7,'completed',$8,$9)`,
		execID, tenantID, journeyID, routeID, t0.Format("2006-01-02"), vehicleID, driverID, t0, t1)
	require.NoError(t, err)

	for i := 0; i < 12; i++ {
		at := t0.Add(time.Duration(i*2) * time.Minute)
		_, err = pool.Exec(ctx, `
INSERT INTO vehicle_telemetry_points (
    tenant_id, vehicle_id, journey_id, recorded_at, received_at, lat, lng
) VALUES ($1,$2,$3,$4,$4,$5,$6)`,
			tenantID, vehicleID, journeyID, at, -23.55+float64(i)*0.0002, -46.63+float64(i)*0.0002)
		require.NoError(t, err)
	}

	_, err = pool.Exec(ctx, `
INSERT INTO vehicle_live_position (tenant_id, vehicle_id, journey_id, recorded_at, received_at, lat, lng)
VALUES ($1,$2,$3,$4,$4,-23.55,-46.63)`, tenantID, vehicleID, journeyID, t1)
	require.NoError(t, err)

	uc := telemetryapp.NewComputeRouteExecutionKmUseCase(
		NewPostgresExecutionContextAdapter(pool),
		NewPostgresTrailQueryReader(pool),
		NewPostgresGpsMetricsStore(pool),
		NewPostgresLivePositionStore(pool),
	)
	require.NoError(t, uc.Execute(ctx, tenantID, execID))

	var liveCount int
	require.NoError(t, pool.QueryRow(ctx, `
SELECT COUNT(*) FROM vehicle_live_position WHERE tenant_id = $1 AND vehicle_id = $2`,
		tenantID, vehicleID).Scan(&liveCount))
	require.Equal(t, 0, liveCount)

	got, err := NewPostgresGpsMetricsStore(pool).GetRouteExecutionMetrics(ctx, tenantID, execID)
	require.NoError(t, err)
	require.NotNil(t, got.UsefulKm)
	require.Greater(t, *got.UsefulKm, 0.0)
	require.False(t, got.UsefulKmEstimated)
	require.Equal(t, "good", string(got.Quality))
}
