package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	tdomain "github.com/FlavioVilaca/tracking/internal/telemetry/domain"
)

type ctxStub struct {
	opCtx tdomain.OperationalContext
	err   error
}

func (c *ctxStub) ResolveOperationalContext(context.Context, uuid.UUID, uuid.UUID) (tdomain.OperationalContext, error) {
	return c.opCtx, c.err
}

type trailGapStub struct {
	last *time.Time
	err  error
}

func (s *trailGapStub) LastTrailRecordedAt(context.Context, uuid.UUID, uuid.UUID) (*time.Time, error) {
	return s.last, s.err
}

type affStub struct {
	ok bool
}

func (a *affStub) ExecutionBelongsToDriverJourney(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) bool {
	return a.ok
}

type liveStub struct {
	next []bool
	i    int
	calls int
}

func (s *liveStub) UpsertIfNewer(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, tdomain.TelemetryPoint, time.Time, time.Duration) (bool, error) {
	s.calls++
	if s.i >= len(s.next) {
		return false, nil
	}
	ok := s.next[s.i]
	s.i++
	return ok, nil
}

func (s *liveStub) Delete(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}

type trailStub struct {
	batchCalls int
	batchErr   error
}

func (r *trailStub) AppendBatch(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, []tdomain.TelemetryPoint, []time.Time) error {
	r.batchCalls++
	return r.batchErr
}

func TestIngestBatch_SecondPointDroppedWhenLimiterRejects(t *testing.T) {
	t.Parallel()
	jid, vid := uuid.New(), uuid.New()
	trail := &trailStub{}
	live := &liveStub{next: []bool{true, false}}
	uc := NewIngestBatchUseCase(
		&ctxStub{opCtx: tdomain.OperationalContext{JourneyID: jid, VehicleID: vid, Mode: tdomain.IngestModeLiveAndTrail}},
		&affStub{ok: true},
		live,
		trail,
		&trailGapStub{},
		9000,
	)
	t0 := time.Date(2026, 5, 12, 10, 0, 0, 0, time.UTC)
	out, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), []tdomain.TelemetryPoint{
		{RecordedAt: t0, Lat: 1, Lng: 2},
		{RecordedAt: t0.Add(500 * time.Millisecond), Lat: 3, Lng: 4},
	})
	require.NoError(t, err)
	require.Equal(t, 1, out.AcceptedCount)
	require.Equal(t, 1, out.DroppedCount)
	require.Equal(t, 1, trail.batchCalls)
}

func TestIngestBatch_NoActiveJourney(t *testing.T) {
	t.Parallel()
	uc := NewIngestBatchUseCase(
		&ctxStub{err: tdomain.ErrNoActiveJourney},
		&affStub{ok: true},
		&liveStub{next: []bool{true}},
		&trailStub{},
		&trailGapStub{},
		9000,
	)
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), []tdomain.TelemetryPoint{
		{RecordedAt: time.Unix(1, 0).UTC(), Lat: 1, Lng: 2},
	})
	require.ErrorIs(t, err, tdomain.ErrNoActiveJourney)
}

func TestIngestBatch_AllDroppedWhenLimiterAlwaysFalse(t *testing.T) {
	t.Parallel()
	jid, vid := uuid.New(), uuid.New()
	trail := &trailStub{}
	uc := NewIngestBatchUseCase(
		&ctxStub{opCtx: tdomain.OperationalContext{JourneyID: jid, VehicleID: vid, Mode: tdomain.IngestModeLiveAndTrail}},
		&affStub{ok: true},
		&liveStub{next: []bool{false, false}},
		trail,
		&trailGapStub{},
		9000,
	)
	t0 := time.Date(2026, 5, 12, 10, 0, 0, 0, time.UTC)
	out, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), []tdomain.TelemetryPoint{
		{RecordedAt: t0, Lat: 1, Lng: 2},
		{RecordedAt: t0.Add(500 * time.Millisecond), Lat: 1, Lng: 2},
	})
	require.NoError(t, err)
	require.Equal(t, 0, out.AcceptedCount)
	require.Equal(t, 2, out.DroppedCount)
	require.Equal(t, 0, trail.batchCalls)
}

func TestIngestBatch_StripInvalidRouteExecutionID(t *testing.T) {
	t.Parallel()
	jid, vid := uuid.New(), uuid.New()
	trail := &trailStub{}
	uc := NewIngestBatchUseCase(
		&ctxStub{opCtx: tdomain.OperationalContext{JourneyID: jid, VehicleID: vid, Mode: tdomain.IngestModeLiveAndTrail}},
		&affStub{ok: false},
		&liveStub{next: []bool{true}},
		trail,
		&trailGapStub{},
		9000,
	)
	rid := uuid.New()
	t0 := time.Date(2026, 5, 12, 10, 0, 0, 0, time.UTC)
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), []tdomain.TelemetryPoint{
		{RecordedAt: t0, Lat: 1, Lng: 2, RouteExecutionID: &rid},
	})
	require.NoError(t, err)
	require.Equal(t, 1, trail.batchCalls)
}

func TestIngestBatch_TrailOnlySkipsLive(t *testing.T) {
	t.Parallel()
	jid, vid := uuid.New(), uuid.New()
	trail := &trailStub{}
	live := &liveStub{next: []bool{true, true}}
	t0 := time.Date(2026, 5, 12, 10, 0, 0, 0, time.UTC)
	uc := NewIngestBatchUseCase(
		&ctxStub{opCtx: tdomain.OperationalContext{JourneyID: jid, VehicleID: vid, Mode: tdomain.IngestModeTrailOnly}},
		&affStub{ok: true},
		live,
		trail,
		&trailGapStub{},
		9000,
	)
	out, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), []tdomain.TelemetryPoint{
		{RecordedAt: t0, Lat: 1, Lng: 2},
		{RecordedAt: t0.Add(10 * time.Second), Lat: 1.1, Lng: 2.1},
	})
	require.NoError(t, err)
	require.Equal(t, 2, out.AcceptedCount)
	require.Equal(t, 0, live.calls)
	require.Equal(t, 1, trail.batchCalls)
}

func TestIngestBatch_TrailOnlyEnforcesGap(t *testing.T) {
	t.Parallel()
	jid, vid := uuid.New(), uuid.New()
	trail := &trailStub{}
	t0 := time.Date(2026, 5, 12, 10, 0, 0, 0, time.UTC)
	last := t0
	uc := NewIngestBatchUseCase(
		&ctxStub{opCtx: tdomain.OperationalContext{JourneyID: jid, VehicleID: vid, Mode: tdomain.IngestModeTrailOnly}},
		&affStub{ok: true},
		&liveStub{},
		trail,
		&trailGapStub{last: &last},
		9000,
	)
	out, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), []tdomain.TelemetryPoint{
		{RecordedAt: t0.Add(1 * time.Second), Lat: 1, Lng: 2},
	})
	require.NoError(t, err)
	require.Equal(t, 0, out.AcceptedCount)
	require.Equal(t, 1, out.DroppedCount)
}

func TestIngestBatch_TrailOnlyDropsLatePointsAfterRouteEnd(t *testing.T) {
	t.Parallel()
	jid, vid := uuid.New(), uuid.New()
	trail := &trailStub{}
	ended := time.Date(2026, 5, 12, 10, 30, 0, 0, time.UTC)
	uc := NewIngestBatchUseCase(
		&ctxStub{opCtx: tdomain.OperationalContext{
			JourneyID: jid, VehicleID: vid, Mode: tdomain.IngestModeTrailOnly,
			IgnoreTrailAtOrBefore: &ended,
		}},
		&affStub{ok: true},
		&liveStub{next: []bool{true}},
		trail,
		&trailGapStub{},
		9000,
	)
	out, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), []tdomain.TelemetryPoint{
		{RecordedAt: ended.Add(-time.Minute), Lat: 1, Lng: 2},
		{RecordedAt: ended.Add(30 * time.Second), Lat: 1.1, Lng: 2.1},
	})
	require.NoError(t, err)
	require.Equal(t, 1, out.AcceptedCount)
	require.Equal(t, 1, out.DroppedCount)
	require.Equal(t, 1, trail.batchCalls)
}
