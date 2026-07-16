//go:build integration

package infrastructure

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

func TestPostgres_journeyExecutionEvents_roundTrip(t *testing.T) {
	t.Parallel()
	pool, cleanup := setupPool(t)
	defer cleanup()

	ctx := context.Background()
	tid := testfixtures.SeedTenant(t, pool, "PgRE", testfixtures.FreshTenantCNPJ())
	drvUser := testfixtures.SeedUser(t, pool, tid)
	cid := testfixtures.SeedClient(t, pool, tid, testfixtures.FreshClientCNPJ())
	vid := testfixtures.SeedVehicle(t, pool, tid, testfixtures.FreshPlate("PG"), 18, "active")
	did := testfixtures.SeedDriver(t, pool, tid, drvUser, "active")
	rid := testfixtures.SeedPublishedRoute(t, pool, tid, cid, vid, did)

	repo := NewPostgres(pool)

	opDay := time.Date(2026, 8, 15, 0, 0, 0, 0, time.UTC)
	journey := rexecd.DriverJourney{
		ID:              uuid.New(),
		TenantID:        tid,
		DriverID:        did,
		OperationalDate: opDay,
		Status:          rexecd.JourneyActive,
		StartedAt:       time.Now().UTC(),
	}
	require.NoError(t, repo.InsertJourney(ctx, &journey))

	gotActive, err := repo.GetActiveForDriver(ctx, tid, did)
	require.NoError(t, err)
	require.NotNil(t, gotActive)

	ex := rexecd.RouteExecution{
		ID:                    uuid.New(),
		TenantID:              tid,
		JourneyID:             journey.ID,
		RouteID:               rid,
		OperationalDate:       opDay,
		Direction:             rexecd.DirectionOutbound,
		EffectiveVehicleID:    vid,
		EffectiveDriverID:     did,
		Status:                rexecd.ExecPlanned,
		RoutePublishedVersion: ptrIntRepo(2),
	}
	require.NoError(t, repo.InsertExecution(ctx, &ex))

	fetched, err := repo.GetByID(ctx, tid, ex.ID)
	require.NoError(t, err)
	require.Equal(t, rexecd.ExecPlanned, fetched.Status)

	noneInProg, err := repo.GetInProgressForJourney(ctx, tid, journey.ID)
	require.NoError(t, err)
	require.Nil(t, noneInProg)

	inProg := rexecd.ExecInProgress
	started := time.Now().UTC().Add(-time.Minute)
	patched, err := repo.PatchExecution(ctx, tid, ex.ID, rexecd.RouteExecutionUpdate{
		Status:                   inProg,
		SetStartedAt:             true,
		StartedAt:                &started,
		SetRoutePublishedVersion: true,
		RoutePublishedVersion:    ptrIntRepo(2),
	})
	require.NoError(t, err)
	require.Equal(t, rexecd.ExecInProgress, patched.Status)

	gotInProg, err := repo.GetInProgressForJourney(ctx, tid, journey.ID)
	require.NoError(t, err)
	require.NotNil(t, gotInProg)
	require.Equal(t, ex.ID, gotInProg.ID)
	require.Equal(t, vid, gotInProg.EffectiveVehicleID)

	busy, err := repo.HasInProgressExecutions(ctx, tid, journey.ID)
	require.NoError(t, err)
	require.True(t, busy)

	ev := rexecd.ExecutionEvent{
		ID:               uuid.New(),
		TenantID:         tid,
		JourneyID:        &journey.ID,
		RouteExecutionID: &ex.ID,
		EventType:        rexecd.EventNote,
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: time.Now().UTC(),
	}
	require.NoError(t, repo.InsertEvent(ctx, &ev))

	found, err := repo.FindByClientEventID(ctx, tid, ev.ClientEventID)
	require.NoError(t, err)
	require.NotNil(t, found)

	listDriver, err := repo.ListForDriverOperationalDate(ctx, tid, did, opDay)
	require.NoError(t, err)
	require.Len(t, listDriver, 1)

	xs, total, err := repo.ListAdmin(ctx, rexecd.ExecutionListFilter{
		TenantID: tid, Page: 1, PerPage: 10,
	})
	require.NoError(t, err)
	require.GreaterOrEqual(t, total, 1)
	require.NotEmpty(t, xs)

	contRef := ex.ID
	cont := rexecd.RouteExecution{
		ID:                 uuid.New(),
		TenantID:           tid,
		JourneyID:          journey.ID,
		RouteID:            rid,
		OperationalDate:    opDay,
		Direction:          rexecd.DirectionOutbound,
		EffectiveVehicleID: vid,
		EffectiveDriverID:  did,
		Status:             rexecd.ExecPlanned,
		ContingenciaRef:    &contRef,
	}
	require.NoError(t, repo.InsertExecution(ctx, &cont))

	ok, err := repo.HasContinuationInFlight(ctx, tid, ex.ID)
	require.NoError(t, err)
	require.True(t, ok)

	gotByDay, err := repo.GetByDriverAndDate(ctx, tid, did, opDay)
	require.NoError(t, err)
	require.NotNil(t, gotByDay)

	gotByID, err := repo.GetJourneyByID(ctx, tid, journey.ID)
	require.NoError(t, err)
	require.NotNil(t, gotByID)

	assignUser := testfixtures.SeedUser(t, pool, tid)
	newDriver := testfixtures.SeedDriver(t, pool, tid, assignUser, "active")
	updDriverExec := rexecd.RouteExecution{
		ID:                    uuid.New(),
		TenantID:              tid,
		JourneyID:             journey.ID,
		RouteID:               rid,
		OperationalDate:       opDay,
		Direction:             rexecd.DirectionOutbound,
		EffectiveVehicleID:    vid,
		EffectiveDriverID:     did,
		Status:                rexecd.ExecPlanned,
		RoutePublishedVersion: ptrIntRepo(2),
	}
	require.NoError(t, repo.InsertExecution(ctx, &updDriverExec))
	patchedDrv, err := repo.UpdateAssignment(ctx, tid, updDriverExec.ID, newDriver, rexecd.ExecAwaitingDriver)
	require.NoError(t, err)
	require.Equal(t, newDriver, patchedDrv.EffectiveDriverID)

	endLat := -23.5
	endLng := -46.6
	closeDay := opDay.AddDate(0, 0, 1)
	closedJ := rexecd.DriverJourney{
		ID:              uuid.New(),
		TenantID:        tid,
		DriverID:        did,
		OperationalDate: closeDay,
		Status:          rexecd.JourneyActive,
		StartedAt:       time.Now().UTC(),
	}
	require.NoError(t, repo.InsertJourney(ctx, &closedJ))
	outJ, err := repo.Close(ctx, tid, closedJ.ID, time.Now().UTC(), &endLat, &endLng)
	require.NoError(t, err)
	require.Equal(t, rexecd.JourneyClosed, outJ.Status)
	require.NotNil(t, outJ.EndedAt)
}

func TestPostgres_ListPassengerIDsBoardingResolvedForExecution(t *testing.T) {
	t.Parallel()
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()

	tid := testfixtures.SeedTenant(t, pool, "BoardRes", testfixtures.FreshTenantCNPJ())
	uDrv := testfixtures.SeedUser(t, pool, tid)
	cid := testfixtures.SeedClient(t, pool, tid, testfixtures.FreshClientCNPJ())
	vid := testfixtures.SeedVehicle(t, pool, tid, testfixtures.FreshPlate("BRD"), 20, "active")
	did := testfixtures.SeedDriver(t, pool, tid, uDrv, "active")
	rid := testfixtures.SeedPublishedRoute(t, pool, tid, cid, vid, did)

	repo := NewPostgres(pool)
	opDay := time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC)
	journey := rexecd.DriverJourney{
		ID:              uuid.New(),
		TenantID:        tid,
		DriverID:        did,
		OperationalDate: opDay,
		Status:          rexecd.JourneyActive,
		StartedAt:       time.Now().UTC(),
	}
	require.NoError(t, repo.InsertJourney(ctx, &journey))

	started := time.Now().UTC().Add(-time.Minute)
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
		StartedAt:             &started,
		RoutePublishedVersion: ptrIntRepo(1),
	}
	require.NoError(t, repo.InsertExecution(ctx, &ex))

	ppID := uuid.New()
	_, err := pool.Exec(ctx,
		`INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng)
		 VALUES ($1,$2,$3,1,'PP',-23.5,-46.6)`,
		ppID, tid, rid,
	)
	require.NoError(t, err)

	u1 := testfixtures.SeedUser(t, pool, tid)
	u2 := testfixtures.SeedUser(t, pool, tid)
	u3 := testfixtures.SeedUser(t, pool, tid)
	p1 := uuid.New()
	p2 := uuid.New()
	p3 := uuid.New()
	for _, row := range []struct {
		id     uuid.UUID
		userID uuid.UUID
		name   string
	}{
		{p1, u1, "PaxA"},
		{p2, u2, "PaxB"},
		{p3, u3, "PaxC"},
	} {
		_, err = pool.Exec(ctx,
			`INSERT INTO passengers (id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, residential_street, residential_city, residential_state, status)
			 VALUES ($1,$2,$3,$4,$7,$5,$6,'Rua','City','SP','active')`,
			row.id, tid, row.userID, cid, ppID, row.name, rid,
		)
		require.NoError(t, err)
	}

	ids, err := repo.ListPassengerIDsBoardingResolvedForExecution(ctx, tid, ex.ID)
	require.NoError(t, err)
	require.Empty(t, ids)

	jid := journey.ID
	ridExec := ex.ID
	evBoard := rexecd.ExecutionEvent{
		ID:               uuid.New(),
		TenantID:         tid,
		JourneyID:        &jid,
		RouteExecutionID: &ridExec,
		EventType:        rexecd.EventPassengerBoarded,
		PassengerID:      &p1,
		Payload:          []byte(`{}`),
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: time.Now().UTC(),
	}
	require.NoError(t, repo.InsertEvent(ctx, &evBoard))

	evAbs := rexecd.ExecutionEvent{
		ID:               uuid.New(),
		TenantID:         tid,
		JourneyID:        &jid,
		RouteExecutionID: &ridExec,
		EventType:        rexecd.EventPassengerAbsent,
		PassengerID:      &p2,
		Payload:          []byte(`{}`),
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: time.Now().UTC(),
	}
	require.NoError(t, repo.InsertEvent(ctx, &evAbs))

	ids, err = repo.ListPassengerIDsBoardingResolvedForExecution(ctx, tid, ex.ID)
	require.NoError(t, err)
	require.Len(t, ids, 2)
	got := make(map[uuid.UUID]struct{})
	for _, id := range ids {
		got[id] = struct{}{}
	}
	require.Contains(t, got, p1)
	require.Contains(t, got, p2)
	require.NotContains(t, got, p3)
}

func TestPostgres_ListOpenInterruptedContingencyForOperationalDate(t *testing.T) {
	t.Parallel()
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()

	tid := testfixtures.SeedTenant(t, pool, "OpenCont", testfixtures.FreshTenantCNPJ())
	uA := testfixtures.SeedUser(t, pool, tid)
	uB := testfixtures.SeedUser(t, pool, tid)
	cid := testfixtures.SeedClient(t, pool, tid, testfixtures.FreshClientCNPJ())
	vid := testfixtures.SeedVehicle(t, pool, tid, testfixtures.FreshPlate("OPN"), 18, "active")
	didA := testfixtures.SeedDriver(t, pool, tid, uA, "active")
	didB := testfixtures.SeedDriver(t, pool, tid, uB, "active")
	rid := testfixtures.SeedPublishedRoute(t, pool, tid, cid, vid, didA)
	repo := NewPostgres(pool)
	opDay := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	ended := time.Now().UTC().Add(-time.Hour)

	jA := rexecd.DriverJourney{
		ID: uuid.New(), TenantID: tid, DriverID: didA, OperationalDate: opDay,
		Status: rexecd.JourneyActive, StartedAt: time.Now().UTC(),
	}
	require.NoError(t, repo.InsertJourney(ctx, &jA))
	jB := rexecd.DriverJourney{
		ID: uuid.New(), TenantID: tid, DriverID: didB, OperationalDate: opDay,
		Status: rexecd.JourneyActive, StartedAt: time.Now().UTC(),
	}
	require.NoError(t, repo.InsertJourney(ctx, &jB))

	exOpen := rexecd.RouteExecution{
		ID:                    uuid.New(),
		TenantID:              tid,
		JourneyID:             jA.ID,
		RouteID:               rid,
		OperationalDate:       opDay,
		Direction:             rexecd.DirectionOutbound,
		EffectiveVehicleID:    vid,
		EffectiveDriverID:     didA,
		Status:                rexecd.ExecInterruptedContingency,
		StartedAt:             &ended,
		EndedAt:               &ended,
		RoutePublishedVersion: ptrIntRepo(1),
	}
	require.NoError(t, repo.InsertExecution(ctx, &exOpen))

	open, err := repo.ListOpenInterruptedContingencyForOperationalDate(ctx, tid, opDay)
	require.NoError(t, err)
	require.Len(t, open, 1)
	require.Equal(t, exOpen.ID, open[0].ID)

	cont := rexecd.RouteExecution{
		ID:                    uuid.New(),
		TenantID:              tid,
		JourneyID:             jB.ID,
		RouteID:               rid,
		OperationalDate:       opDay,
		Direction:             rexecd.DirectionOutbound,
		EffectiveVehicleID:    vid,
		EffectiveDriverID:     didB,
		Status:                rexecd.ExecPlanned,
		RoutePublishedVersion: ptrIntRepo(1),
		ContingenciaRef:       &exOpen.ID,
	}
	require.NoError(t, repo.InsertExecution(ctx, &cont))

	open2, err := repo.ListOpenInterruptedContingencyForOperationalDate(ctx, tid, opDay)
	require.NoError(t, err)
	require.Empty(t, open2)
}

func ptrIntRepo(v int) *int { return &v }
