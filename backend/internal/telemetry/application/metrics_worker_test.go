package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	tdomain "github.com/FlavioVilaca/tracking/internal/telemetry/domain"
)

func TestMetricsWorker_nilSafe(t *testing.T) {
	t.Parallel()
	var w *MetricsWorker
	w.Start(context.Background())
	w.Stop()
	w.EnqueueRouteExecutionEnded(context.Background(), uuid.New(), uuid.New())
	w.EnqueueJourneyEnded(context.Background(), uuid.New(), uuid.New())
}

func TestMetricsWorker_queueFullDropsJob(t *testing.T) {
	t.Parallel()
	uc := NewComputeRouteExecutionKmUseCase(
		&execCtxStub{err: tdomain.ErrNoActiveJourney},
		&trailQueryStub{},
		&metricsStoreStub{},
		nil,
	)
	w := NewMetricsWorker(uc, nil, 1)
	w.ch = make(chan metricsJob, 1)
	w.ch <- metricsJob{kind: jobRouteExecutionEnded, tenantID: uuid.New()}
	w.EnqueueRouteExecutionEnded(context.Background(), uuid.New(), uuid.New())
}

func TestMetricsWorker_journeyEndedJob(t *testing.T) {
	t.Parallel()
	uc := NewComputeRouteExecutionKmUseCase(&execCtxStub{}, &trailQueryStub{}, &metricsStoreStub{}, nil)
	w := NewMetricsWorker(uc, nil, 4)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w.Start(ctx)
	w.EnqueueJourneyEnded(context.Background(), uuid.New(), uuid.New())
	time.Sleep(50 * time.Millisecond)
}

func TestMetricsWorker_stopClosesLoop(t *testing.T) {
	t.Parallel()
	uc := NewComputeRouteExecutionKmUseCase(&execCtxStub{}, &trailQueryStub{}, &metricsStoreStub{}, nil)
	w := NewMetricsWorker(uc, nil, 2)
	ctx := context.Background()
	w.Start(ctx)
	w.Stop()
}

func TestComputeRouteExecutionKm_nilDeps(t *testing.T) {
	t.Parallel()
	uc := NewComputeRouteExecutionKmUseCase(nil, nil, nil, nil)
	err := uc.Execute(context.Background(), uuid.New(), uuid.New())
	require.Error(t, err)
}

func TestComputeRouteExecutionKm_interruptedContingencyEligible(t *testing.T) {
	t.Parallel()
	t0 := time.Now().UTC()
	window := &tdomain.ExecutionTrailWindow{
		Status: "interrupted_contingency", StartedAt: t0.Add(-time.Hour), EndedAt: t0,
		EstimatedKm: ptrFloat(5),
	}
	store := &metricsStoreStub{}
	uc := NewComputeRouteExecutionKmUseCase(&execCtxStub{window: window}, &trailQueryStub{}, store, nil)
	require.NoError(t, uc.Execute(context.Background(), uuid.New(), uuid.New()))
	require.True(t, store.last.UsefulKmEstimated)
}
