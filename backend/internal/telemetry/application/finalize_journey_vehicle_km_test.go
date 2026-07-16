package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	tdomain "github.com/FlavioVilaca/tracking/internal/telemetry/domain"
)

type windowTrailStub struct {
	points []tdomain.TrailPoint
}

func (s *windowTrailStub) ListTrailPoints(_ context.Context, _, _ uuid.UUID, from, to time.Time) ([]tdomain.TrailPoint, error) {
	out := make([]tdomain.TrailPoint, 0)
	for _, p := range s.points {
		if !p.RecordedAt.Before(from) && !p.RecordedAt.After(to) {
			out = append(out, p)
		}
	}
	return out, nil
}

func TestFinalizeJourneyVehicleKm_deadKmBetweenExecutions(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	jid := uuid.New()
	vid := uuid.New()
	t0 := time.Date(2026, 6, 15, 6, 0, 0, 0, time.UTC)
	tEnd := t0.Add(4 * time.Hour)

	ex1End := t0.Add(90 * time.Minute)
	ex2Start := t0.Add(2 * time.Hour)
	ex2End := t0.Add(3 * time.Hour)

	journey := &tdomain.JourneyTrailWindow{TenantID: tid, JourneyID: jid, StartedAt: t0, EndedAt: tEnd}
	execs := []tdomain.ExecutionTrailWindow{
		{RouteExecutionID: uuid.New(), TenantID: tid, JourneyID: jid, VehicleID: vid, Status: "completed", StartedAt: t0, EndedAt: ex1End, EstimatedKm: ptrFloat(10)},
		{RouteExecutionID: uuid.New(), TenantID: tid, JourneyID: jid, VehicleID: vid, Status: "completed", StartedAt: ex2Start, EndedAt: ex2End, EstimatedKm: ptrFloat(10)},
	}

	trailPoints := []tdomain.TrailPoint{}
	appendSegment := func(from, to time.Time, latBase float64) {
		for at := from; !at.After(to); at = at.Add(2 * time.Minute) {
			trailPoints = append(trailPoints, tdomain.TrailPoint{
				Lat: latBase, Lng: -46.63, RecordedAt: at,
			})
		}
	}
	appendSegment(t0, ex1End, -23.55)
	appendSegment(ex1End.Add(5*time.Minute), ex2Start.Add(-5*time.Minute), -23.56) // dead km segment
	appendSegment(ex2Start, ex2End, -23.57)

	store := &metricsStoreStub{}
	trail := &windowTrailStub{points: trailPoints}
	compute := NewComputeRouteExecutionKmUseCase(&execCtxStub{window: &execs[0]}, trail, store, nil)
	uc := NewFinalizeJourneyVehicleKmUseCase(
		&execCtxStub{journey: journey, windows: execs},
		trail,
		store, store, compute,
	)
	uc.now = func() time.Time { return tEnd }

	require.NoError(t, uc.Execute(context.Background(), tid, jid))
	require.NotNil(t, store.journeyLast)
	require.Greater(t, store.journeyLast.DeadKm, 0.0)
	require.NotNil(t, store.journeyLast.FinalizedAt)
}

func TestFinalizeJourneyVehicleKm_journeyNotClosed(t *testing.T) {
	t.Parallel()
	uc := NewFinalizeJourneyVehicleKmUseCase(
		&execCtxStub{journey: &tdomain.JourneyTrailWindow{StartedAt: time.Now()}},
		&trailQueryStub{}, &metricsStoreStub{}, &metricsStoreStub{}, nil,
	)
	err := uc.Execute(context.Background(), uuid.New(), uuid.New())
	require.Error(t, err)
}
