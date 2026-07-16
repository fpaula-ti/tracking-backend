package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	tdomain "github.com/FlavioVilaca/tracking/internal/telemetry/domain"
)

type execCtxStub struct {
	window   *tdomain.ExecutionTrailWindow
	windows  []tdomain.ExecutionTrailWindow
	journey  *tdomain.JourneyTrailWindow
	err      error
}

func (s *execCtxStub) GetExecutionTrailWindow(context.Context, uuid.UUID, uuid.UUID) (*tdomain.ExecutionTrailWindow, error) {
	return s.window, s.err
}

func (s *execCtxStub) ListExecutionTrailWindowsForJourney(context.Context, uuid.UUID, uuid.UUID) ([]tdomain.ExecutionTrailWindow, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.windows, nil
}

func (s *execCtxStub) GetJourneyTrailWindow(context.Context, uuid.UUID, uuid.UUID) (*tdomain.JourneyTrailWindow, error) {
	return s.journey, s.err
}

type trailQueryStub struct {
	points []tdomain.TrailPoint
	err    error
}

func (s *trailQueryStub) ListTrailPoints(context.Context, uuid.UUID, uuid.UUID, time.Time, time.Time) ([]tdomain.TrailPoint, error) {
	return s.points, s.err
}

type metricsStoreStub struct {
	last         *tdomain.RouteExecutionGpsMetrics
	journeyLast  *tdomain.JourneyVehicleGpsMetrics
	err          error
}

func (s *metricsStoreStub) UpsertRouteExecutionMetrics(_ context.Context, m tdomain.RouteExecutionGpsMetrics) error {
	copyM := m
	s.last = &copyM
	return s.err
}

func (s *metricsStoreStub) GetRouteExecutionMetrics(_ context.Context, _ uuid.UUID, _ uuid.UUID) (*tdomain.RouteExecutionGpsMetrics, error) {
	if s.last == nil {
		return nil, errors.New("not found")
	}
	copyM := *s.last
	return &copyM, nil
}

func (s *metricsStoreStub) FinalizeRouteExecutionMetrics(context.Context, uuid.UUID, uuid.UUID, time.Time) error {
	return s.err
}

func (s *metricsStoreStub) UpsertJourneyVehicleMetrics(_ context.Context, m tdomain.JourneyVehicleGpsMetrics) error {
	copyM := m
	s.journeyLast = &copyM
	return s.err
}

func TestComputeRouteExecutionKm_happyPath(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	rid := uuid.New()
	t0 := time.Date(2026, 6, 1, 8, 0, 0, 0, time.UTC)
	est := 12.5
	window := &tdomain.ExecutionTrailWindow{
		TenantID: tid, RouteExecutionID: rid,
		VehicleID: uuid.New(), Status: "completed",
		StartedAt: t0, EndedAt: t0.Add(20 * time.Minute),
		EstimatedKm: &est,
	}
	points := make([]tdomain.TrailPoint, 0, 12)
	for i := 0; i < 12; i++ {
		points = append(points, tdomain.TrailPoint{
			Lat: -23.55 + float64(i)*0.0001, Lng: -46.63 + float64(i)*0.0001,
			RecordedAt: t0.Add(time.Duration(i*10) * time.Second),
		})
	}
	store := &metricsStoreStub{}
	uc := NewComputeRouteExecutionKmUseCase(&execCtxStub{window: window}, &trailQueryStub{points: points}, store, nil)
	uc.now = func() time.Time { return t0.Add(25 * time.Minute) }

	err := uc.Execute(context.Background(), tid, rid)
	require.NoError(t, err)
	require.NotNil(t, store.last)
	require.False(t, store.last.UsefulKmEstimated)
	require.Equal(t, tdomain.GpsQualityGood, store.last.Quality)
	require.Nil(t, store.last.FinalizedAt)
}

func TestComputeRouteExecutionKm_fallbackEstimated(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	rid := uuid.New()
	t0 := time.Date(2026, 6, 1, 8, 0, 0, 0, time.UTC)
	est := 9.0
	window := &tdomain.ExecutionTrailWindow{
		TenantID: tid, RouteExecutionID: rid,
		VehicleID: uuid.New(), Status: "completed",
		StartedAt: t0, EndedAt: t0.Add(5 * time.Minute),
		EstimatedKm: &est,
	}
	store := &metricsStoreStub{}
	uc := NewComputeRouteExecutionKmUseCase(&execCtxStub{window: window}, &trailQueryStub{points: nil}, store, nil)
	require.NoError(t, uc.Execute(context.Background(), tid, rid))
	require.True(t, store.last.UsefulKmEstimated)
	require.NotNil(t, store.last.UsefulKm)
	require.InDelta(t, est, *store.last.UsefulKm, 0.001)
}

func TestComputeRouteExecutionKm_ineligibleStatus(t *testing.T) {
	t.Parallel()
	window := &tdomain.ExecutionTrailWindow{Status: "in_progress", StartedAt: time.Now(), EndedAt: time.Now()}
	uc := NewComputeRouteExecutionKmUseCase(&execCtxStub{window: window}, &trailQueryStub{}, &metricsStoreStub{}, nil)
	err := uc.Execute(context.Background(), uuid.New(), uuid.New())
	require.ErrorIs(t, err, ErrExecutionNotEligibleForKm)
}

func TestMetricsWorker_enqueuesRouteExecutionJob(t *testing.T) {
	t.Parallel()
	store := &metricsStoreStub{}
	uc := NewComputeRouteExecutionKmUseCase(
		&execCtxStub{window: &tdomain.ExecutionTrailWindow{
			Status: "completed", StartedAt: time.Now().Add(-time.Hour), EndedAt: time.Now(),
			EstimatedKm: ptrFloat(1),
		}},
		&trailQueryStub{},
		store,
		nil,
	)
	worker := NewMetricsWorker(uc, nil, 4)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	worker.Start(ctx)

	worker.EnqueueRouteExecutionEnded(context.Background(), uuid.New(), uuid.New())
	time.Sleep(100 * time.Millisecond)
}

func ptrFloat(v float64) *float64 { return &v }

type liveDeleteStub struct {
	called    bool
	tenantID  uuid.UUID
	vehicleID uuid.UUID
	err       error
}

func (s *liveDeleteStub) UpsertIfNewer(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, tdomain.TelemetryPoint, time.Time, time.Duration) (bool, error) {
	return true, nil
}

func (s *liveDeleteStub) Delete(_ context.Context, tenantID, vehicleID uuid.UUID) error {
	s.called = true
	s.tenantID = tenantID
	s.vehicleID = vehicleID
	return s.err
}

func TestComputeRouteExecutionKm_deletesLivePosition(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	rid := uuid.New()
	vid := uuid.New()
	t0 := time.Date(2026, 6, 1, 8, 0, 0, 0, time.UTC)
	window := &tdomain.ExecutionTrailWindow{
		TenantID: tid, RouteExecutionID: rid, VehicleID: vid,
		Status: "completed", StartedAt: t0, EndedAt: t0.Add(10 * time.Minute),
		EstimatedKm: ptrFloat(5),
	}
	live := &liveDeleteStub{}
	store := &metricsStoreStub{}
	uc := NewComputeRouteExecutionKmUseCase(&execCtxStub{window: window}, &trailQueryStub{}, store, live)
	require.NoError(t, uc.Execute(context.Background(), tid, rid))
	require.True(t, live.called)
	require.Equal(t, tid, live.tenantID)
	require.Equal(t, vid, live.vehicleID)
}
