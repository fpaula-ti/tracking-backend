package infrastructure

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
	tdomain "github.com/FlavioVilaca/tracking/internal/telemetry/domain"
)

func TestInfrastructure_nilPoolGuards(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tid, vid := uuid.New(), uuid.New()
	ts := time.Now().UTC()

	_, err := (&PostgresTrailQueryReader{}).ListTrailPoints(ctx, tid, vid, ts, ts)
	require.Error(t, err)

	_, err = (&PostgresExecutionContextAdapter{}).GetExecutionTrailWindow(ctx, tid, uuid.New())
	require.Error(t, err)
	_, err = (&PostgresExecutionContextAdapter{}).ListExecutionTrailWindowsForJourney(ctx, tid, uuid.New())
	require.Error(t, err)
	_, err = (&PostgresExecutionContextAdapter{}).GetJourneyTrailWindow(ctx, tid, uuid.New())
	require.Error(t, err)

	store := &PostgresGpsMetricsStore{}
	require.Error(t, store.UpsertRouteExecutionMetrics(ctx, tdomain.RouteExecutionGpsMetrics{}))
	_, err = store.GetRouteExecutionMetrics(ctx, tid, uuid.New())
	require.Error(t, err)
	require.Error(t, store.FinalizeRouteExecutionMetrics(ctx, tid, uuid.New(), ts))
	require.Error(t, store.UpsertJourneyVehicleMetrics(ctx, tdomain.JourneyVehicleGpsMetrics{}))

	_, err = (&PostgresLivePositionStore{}).UpsertIfNewer(ctx, tid, vid, uuid.New(), tdomain.TelemetryPoint{}, ts, time.Second)
	require.Error(t, err)
	require.Error(t, (&PostgresLivePositionStore{}).Delete(ctx, tid, vid))

	trail := &PostgresTelemetryTrailStore{}
	require.NoError(t, trail.AppendBatch(ctx, tid, vid, uuid.New(), nil, nil))
	require.Error(t, trail.AppendBatch(ctx, tid, vid, uuid.New(),
		[]tdomain.TelemetryPoint{{RecordedAt: ts, Lat: 1, Lng: 2}},
		[]time.Time{ts, ts},
	))
	require.Error(t, trail.AppendBatch(ctx, tid, vid, uuid.New(),
		[]tdomain.TelemetryPoint{{RecordedAt: ts, Lat: 1, Lng: 2}},
		nil,
	))
}

func TestOperationalContextAdapter_repoErrors(t *testing.T) {
	t.Parallel()
	want := context.Canceled
	jr := journeyRepoStub{active: &rexecd.DriverJourney{ID: uuid.New()}, activeErr: want}
	ad := NewOperationalContextAdapter(jr, routeExecRepoStub{})
	_, err := ad.ResolveOperationalContext(context.Background(), uuid.New(), uuid.New())
	require.ErrorIs(t, err, want)

	jr2 := journeyRepoStub{active: &rexecd.DriverJourney{ID: uuid.New()}}
	ad2 := NewOperationalContextAdapter(jr2, routeExecRepoStub{inProgErr: want})
	_, err = ad2.ResolveOperationalContext(context.Background(), uuid.New(), uuid.New())
	require.ErrorIs(t, err, want)

	did := uuid.New()
	jr3 := journeyRepoStub{active: &rexecd.DriverJourney{ID: uuid.New()}}
	latest := &rexecd.RouteExecution{EffectiveDriverID: did, EffectiveVehicleID: uuid.New()}
	ad3 := NewOperationalContextAdapter(jr3, routeExecRepoStub{latest: latest, latestErr: want})
	_, err = ad3.ResolveOperationalContext(context.Background(), uuid.New(), did)
	require.ErrorIs(t, err, want)

	jr4 := journeyRepoStub{active: &rexecd.DriverJourney{ID: uuid.New()}}
	otherDriver := uuid.New()
	latestOther := &rexecd.RouteExecution{EffectiveDriverID: otherDriver, EffectiveVehicleID: uuid.New()}
	ad4 := NewOperationalContextAdapter(jr4, routeExecRepoStub{latest: latestOther})
	_, err = ad4.ResolveOperationalContext(context.Background(), uuid.New(), did)
	require.ErrorIs(t, err, tdomain.ErrTelemetryVehicleUnresolved)
}

func TestOperationalContextAdapter_executionBelongs_falseCases(t *testing.T) {
	t.Parallel()
	tid, did, jid, rxid := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	adNil := NewOperationalContextAdapter(journeyRepoStub{}, nil)
	require.False(t, adNil.ExecutionBelongsToDriverJourney(context.Background(), tid, did, jid, rxid))

	ad := NewOperationalContextAdapter(journeyRepoStub{}, routeExecRepoStub{byIDErr: context.Canceled})
	require.False(t, ad.ExecutionBelongsToDriverJourney(context.Background(), tid, did, jid, rxid))

	ex := &rexecd.RouteExecution{ID: rxid, JourneyID: uuid.New(), EffectiveDriverID: did}
	ad2 := NewOperationalContextAdapter(journeyRepoStub{}, routeExecRepoStub{byID: ex})
	require.False(t, ad2.ExecutionBelongsToDriverJourney(context.Background(), tid, did, jid, rxid))
}

func TestPartitionManager_nilAndBackgroundNoOp(t *testing.T) {
	t.Parallel()
	require.NoError(t, (*PartitionManager)(nil).RunOnce(context.Background()))
	require.NoError(t, (*PartitionManager)(nil).EnsurePartitionFor(context.Background(), time.Now()))
	require.NoError(t, (*PartitionManager)(nil).DropEmptyPartitions(context.Background(), time.Now()))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	(&PartitionManager{}).StartBackground(ctx)
}

func TestPostgresLivePositionStore_negativeGap(t *testing.T) {
	t.Parallel()
	// negative gap clamped to 0 — exercised via UpsertIfNewer signature only when pool nil
	_, err := (&PostgresLivePositionStore{}).UpsertIfNewer(
		context.Background(), uuid.New(), uuid.New(), uuid.New(),
		tdomain.TelemetryPoint{RecordedAt: time.Now(), Lat: 1, Lng: 2},
		time.Now(), -time.Second,
	)
	require.Error(t, err)
}
