//go:build integration

package infrastructure

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	routeinfra "github.com/FlavioVilaca/tracking/internal/route/infrastructure"
	rexecapp "github.com/FlavioVilaca/tracking/internal/routeexecution/application"
	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

func TestReaders_passengerPickupAndOperabilityGate(t *testing.T) {
	t.Parallel()
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()

	tid := testfixtures.SeedTenant(t, pool, "Readers", testfixtures.FreshTenantCNPJ())
	uDrv := testfixtures.SeedUser(t, pool, tid)
	cid := testfixtures.SeedClient(t, pool, tid, testfixtures.FreshClientCNPJ())
	vid := testfixtures.SeedVehicle(t, pool, tid, testfixtures.FreshPlate("RD"), 20, "active")
	did := testfixtures.SeedDriver(t, pool, tid, uDrv, "active")
	rid := testfixtures.SeedPublishedRoute(t, pool, tid, cid, vid, did)

	ppID := uuid.New()
	_, err := pool.Exec(ctx,
		`INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng)
		 VALUES ($1,$2,$3,1,'Reader PP',-23.5,-46.6)`,
		ppID, tid, rid,
	)
	require.NoError(t, err)
	uPax := testfixtures.SeedUser(t, pool, tid)
	paxID := uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO passengers (id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, residential_street, residential_city, residential_state, status)
		 VALUES ($1,$2,$3,$4,$5,$6,'Reader Pax','Rua','City','SP','active')`,
		paxID, tid, uPax, cid, rid, ppID,
	)
	require.NoError(t, err)

	pickupReader := NewPassengerPickupReader(pool)
	gotRoute, err := pickupReader.GetPassengerRouteID(ctx, tid, paxID)
	require.NoError(t, err)
	require.Equal(t, rid, gotRoute)

	ok, err := pickupReader.PickupBelongsToRoute(ctx, tid, ppID, rid)
	require.NoError(t, err)
	require.True(t, ok)

	routes := routeinfra.NewRepository(pool)
	gate := NewRouteOperabilityGate(routes, routeinfra.NewClientReader(pool), rexecapp.NewStartRouteExecutionUseCase())
	require.NoError(t, gate.AssertOperableForExecutionStart(ctx, tid, rid))
}

func TestPostgres_ListAdmin_filtersByStatus(t *testing.T) {
	t.Parallel()
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()

	tid := testfixtures.SeedTenant(t, pool, "ListAdm", testfixtures.FreshTenantCNPJ())
	uDrv := testfixtures.SeedUser(t, pool, tid)
	cid := testfixtures.SeedClient(t, pool, tid, testfixtures.FreshClientCNPJ())
	vid := testfixtures.SeedVehicle(t, pool, tid, testfixtures.FreshPlate("LA"), 20, "active")
	did := testfixtures.SeedDriver(t, pool, tid, uDrv, "active")
	rid := testfixtures.SeedPublishedRoute(t, pool, tid, cid, vid, did)
	repo := NewPostgres(pool)

	opDay := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	journey := rexecdDriverJourney(tid, did, opDay)
	require.NoError(t, repo.InsertJourney(ctx, &journey))

	planned := rexecdPlannedExecution(tid, journey.ID, rid, opDay, vid, did)
	require.NoError(t, repo.InsertExecution(ctx, &planned))

	cancelled := rexecdPlannedExecution(tid, journey.ID, rid, opDay, vid, did)
	cancelled.Status = rexecd.ExecCancelled
	require.NoError(t, repo.InsertExecution(ctx, &cancelled))

	st := rexecd.ExecPlanned
	items, total, err := repo.ListAdmin(ctx, rexecd.ExecutionListFilter{
		TenantID: tid, Status: &st, Page: 1, PerPage: 20,
	})
	require.NoError(t, err)
	require.GreaterOrEqual(t, total, 1)
	for _, row := range items {
		require.Equal(t, rexecd.ExecPlanned, row.Status)
	}
}

func rexecdDriverJourney(tid, did uuid.UUID, opDay time.Time) rexecd.DriverJourney {
	return rexecd.DriverJourney{
		ID: uuid.New(), TenantID: tid, DriverID: did, OperationalDate: opDay,
		Status: rexecd.JourneyActive, StartedAt: time.Now().UTC(),
	}
}

func rexecdPlannedExecution(tid, journeyID, rid uuid.UUID, opDay time.Time, vid, did uuid.UUID) rexecd.RouteExecution {
	return rexecd.RouteExecution{
		ID: uuid.New(), TenantID: tid, JourneyID: journeyID, RouteID: rid,
		OperationalDate: opDay, Direction: rexecd.DirectionOutbound,
		EffectiveVehicleID: vid, EffectiveDriverID: did, Status: rexecd.ExecPlanned,
		RoutePublishedVersion: ptrIntRepo(1),
	}
}
