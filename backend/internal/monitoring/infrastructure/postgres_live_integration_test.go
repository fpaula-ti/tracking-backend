//go:build integration

package infrastructure

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
	rexecinfra "github.com/FlavioVilaca/tracking/internal/routeexecution/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

func TestPostgresLiveReader_ListExecutionRows_routeFilter(t *testing.T) {
	t.Parallel()
	pool := requireSharedPool(t)
	ctx := context.Background()
	tid := testfixtures.SeedTenant(t, pool, "MonIT", testfixtures.FreshTenantCNPJ())
	drvUser := testfixtures.SeedUser(t, pool, tid)
	vid := testfixtures.SeedVehicle(t, pool, tid, testfixtures.FreshPlate("MON"), 18, "active")
	did := testfixtures.SeedDriver(t, pool, tid, drvUser, "active")
	rid := testfixtures.SeedPublishedRoute(t, pool, tid, vid, did)

	ppID := uuid.New()
	_, err := pool.Exec(ctx,
		`INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng)
		 VALUES ($1,$2,$3,1,'P1',-23.5000000,-46.6000000)`,
		ppID, tid, rid,
	)
	require.NoError(t, err)

	opDay := time.Date(2026, 8, 15, 0, 0, 0, 0, time.UTC)
	repo := rexecinfra.NewPostgres(pool)
	journey := rexecd.DriverJourney{
		ID:              uuid.New(),
		TenantID:        tid,
		DriverID:        did,
		OperationalDate: opDay,
		Status:          rexecd.JourneyActive,
		StartedAt:       time.Now().UTC(),
	}
	require.NoError(t, repo.InsertJourney(ctx, &journey))

	v := 2
	ex := rexecd.RouteExecution{
		ID:                    uuid.New(),
		TenantID:              tid,
		JourneyID:             journey.ID,
		RouteID:               rid,
		OperationalDate:       opDay,
		Direction:             rexecd.DirectionOutbound,
		EffectiveVehicleID:    vid,
		EffectiveDriverID:     did,
		Status:                rexecd.ExecInProgress,
		RoutePublishedVersion: &v,
	}
	require.NoError(t, repo.InsertExecution(ctx, &ex))

	reader := NewPostgresLiveReader(pool)
	all, err := reader.ListExecutionRows(ctx, tid, opDay, nil)
	require.NoError(t, err)
	require.Len(t, all, 1)
	require.Equal(t, ex.ID, all[0].RouteExecutionID)

	wrongRoute := uuid.New()
	filtered, err := reader.ListExecutionRows(ctx, tid, opDay, &wrongRoute)
	require.NoError(t, err)
	require.Len(t, filtered, 0)

	matched, err := reader.ListExecutionRows(ctx, tid, opDay, &rid)
	require.NoError(t, err)
	require.Len(t, matched, 1)

	board, err := reader.ListExecutionBoardRows(ctx, tid, rid, opDay)
	require.NoError(t, err)
	require.Len(t, board, 1)
	require.Equal(t, ex.ID, board[0].RouteExecutionID)
	require.Equal(t, ppID, board[0].PickupPointID)
	require.Equal(t, int32(1), board[0].SequenceOrder)
}

func TestPostgresLiveReader_RouteExists_andTenantConfig(t *testing.T) {
	t.Parallel()
	pool := requireSharedPool(t)
	ctx := context.Background()
	tid := testfixtures.SeedTenant(t, pool, "MonCfg", testfixtures.FreshTenantCNPJ())
	vid := testfixtures.SeedVehicle(t, pool, tid, testfixtures.FreshPlate("CFG"), 20, "active")
	u := testfixtures.SeedUser(t, pool, tid)
	did := testfixtures.SeedDriver(t, pool, tid, u, "active")
	rid := testfixtures.SeedPublishedRoute(t, pool, tid, vid, did)

	reader := NewPostgresLiveReader(pool)
	ok, err := reader.RouteExists(ctx, tid, rid)
	require.NoError(t, err)
	require.True(t, ok)

	missing, err := reader.RouteExists(ctx, tid, uuid.New())
	require.NoError(t, err)
	require.False(t, missing)

	tz, err := reader.GetTenantTimezone(ctx, tid)
	require.NoError(t, err)
	require.Equal(t, "America/Sao_Paulo", tz)

	buf, err := reader.GetDefaultArrivalBufferMin(ctx, tid)
	require.NoError(t, err)
	require.GreaterOrEqual(t, buf, int32(0))
}

func TestPostgresLiveReader_ListExecutionBoardRows_boardingCounts(t *testing.T) {
	t.Parallel()
	pool := requireSharedPool(t)
	ctx := context.Background()
	tid := testfixtures.SeedTenant(t, pool, "MonBrd", testfixtures.FreshTenantCNPJ())
	drvUser := testfixtures.SeedUser(t, pool, tid)
	vid := testfixtures.SeedVehicle(t, pool, tid, testfixtures.FreshPlate("BRD"), 20, "active")
	did := testfixtures.SeedDriver(t, pool, tid, drvUser, "active")
	rid := testfixtures.SeedPublishedRoute(t, pool, tid, vid, did)

	ppID := uuid.New()
	_, err := pool.Exec(ctx,
		`INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng)
		 VALUES ($1,$2,$3,1,'PP-Board',-23.5,-46.6)`,
		ppID, tid, rid,
	)
	require.NoError(t, err)

	u1 := testfixtures.SeedUser(t, pool, tid)
	u2 := testfixtures.SeedUser(t, pool, tid)
	p1 := uuid.New()
	p2 := uuid.New()
	for _, row := range []struct {
		id     uuid.UUID
		userID uuid.UUID
		name   string
	}{
		{p1, u1, "PaxA"},
		{p2, u2, "PaxB"},
	} {
		_, err = pool.Exec(ctx,
			`INSERT INTO passengers (id, tenant_id, user_id, route_id, pickup_point_id, name, residential_street, residential_city, residential_state, status)
			 VALUES ($1,$2,$3,$4,$5,$6,'Rua','City','SP','active')`,
			row.id, tid, row.userID, rid, ppID, row.name,
		)
		require.NoError(t, err)
	}

	opDay := time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC)
	rexRepo := rexecinfra.NewPostgres(pool)
	journey := rexecd.DriverJourney{
		ID: uuid.New(), TenantID: tid, DriverID: did, OperationalDate: opDay,
		Status: rexecd.JourneyActive, StartedAt: time.Now().UTC(),
	}
	require.NoError(t, rexRepo.InsertJourney(ctx, &journey))
	pub := 1
	ex := rexecd.RouteExecution{
		ID: uuid.New(), TenantID: tid, JourneyID: journey.ID, RouteID: rid,
		OperationalDate: opDay, Direction: rexecd.DirectionOutbound,
		EffectiveVehicleID: vid, EffectiveDriverID: did, Status: rexecd.ExecInProgress,
		RoutePublishedVersion: &pub,
	}
	require.NoError(t, rexRepo.InsertExecution(ctx, &ex))

	jid := journey.ID
	ridExec := ex.ID
	evBoard := rexecd.ExecutionEvent{
		ID: uuid.New(), TenantID: tid, JourneyID: &jid, RouteExecutionID: &ridExec,
		EventType: rexecd.EventPassengerBoarded, PassengerID: &p1, PickupPointID: &ppID,
		ClientEventID: uuid.New(), DeviceOccurredAt: time.Now().UTC(),
	}
	require.NoError(t, rexRepo.InsertEvent(ctx, &evBoard))
	evAbs := rexecd.ExecutionEvent{
		ID: uuid.New(), TenantID: tid, JourneyID: &jid, RouteExecutionID: &ridExec,
		EventType: rexecd.EventPassengerAbsent, PassengerID: &p2, PickupPointID: &ppID,
		ClientEventID: uuid.New(), DeviceOccurredAt: time.Now().UTC(),
	}
	require.NoError(t, rexRepo.InsertEvent(ctx, &evAbs))

	reader := NewPostgresLiveReader(pool)
	rows, err := reader.ListExecutionBoardRows(ctx, tid, rid, opDay)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, int64(1), rows[0].BoardedCount)
	require.Equal(t, int64(1), rows[0].AbsentCount)
	require.Equal(t, int64(2), rows[0].PassengersAtStop)
}

func TestPostgresLiveReader_ListExecutionRows_polylineAndTimestamps(t *testing.T) {
	t.Parallel()
	pool := requireSharedPool(t)
	ctx := context.Background()
	tid := testfixtures.SeedTenant(t, pool, "MonPoly", testfixtures.FreshTenantCNPJ())
	drvUser := testfixtures.SeedUser(t, pool, tid)
	vid := testfixtures.SeedVehicle(t, pool, tid, testfixtures.FreshPlate("POL"), 20, "active")
	did := testfixtures.SeedDriver(t, pool, tid, drvUser, "active")
	rid := testfixtures.SeedPublishedRoute(t, pool, tid, vid, did)

	polyline := "encoded_polyline_fixture"
	_, err := pool.Exec(ctx, `UPDATE routes SET encoded_polyline = $1 WHERE id = $2 AND tenant_id = $3`, polyline, rid, tid)
	require.NoError(t, err)

	opDay := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	repo := rexecinfra.NewPostgres(pool)
	journey := rexecd.DriverJourney{
		ID: uuid.New(), TenantID: tid, DriverID: did, OperationalDate: opDay,
		Status: rexecd.JourneyActive, StartedAt: time.Now().UTC(),
	}
	require.NoError(t, repo.InsertJourney(ctx, &journey))

	started := time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC)
	ended := started.Add(45 * time.Minute)
	pub := 1
	ex := rexecd.RouteExecution{
		ID: uuid.New(), TenantID: tid, JourneyID: journey.ID, RouteID: rid,
		OperationalDate: opDay, Direction: rexecd.DirectionOutbound,
		EffectiveVehicleID: vid, EffectiveDriverID: did, Status: rexecd.ExecCompleted,
		StartedAt: &started, EndedAt: &ended, RoutePublishedVersion: &pub,
	}
	require.NoError(t, repo.InsertExecution(ctx, &ex))

	reader := NewPostgresLiveReader(pool)
	rows, err := reader.ListExecutionRows(ctx, tid, opDay, nil)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, ex.ID, rows[0].RouteExecutionID)
	require.NotNil(t, rows[0].EncodedPolyline)
	require.Equal(t, polyline, *rows[0].EncodedPolyline)
	require.NotNil(t, rows[0].StartedAt)
	require.NotNil(t, rows[0].EndedAt)
	require.Equal(t, started.UTC(), rows[0].StartedAt.UTC())
	require.Equal(t, ended.UTC(), rows[0].EndedAt.UTC())
	require.NotEmpty(t, rows[0].VehicleLabel)
	require.GreaterOrEqual(t, rows[0].PassengersOnRoute, int64(0))
}
