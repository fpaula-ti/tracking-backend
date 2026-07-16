package application

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
)

const metricsWorkerTimeout = 2 * time.Minute

type metricsJobKind int

const (
	jobRouteExecutionEnded metricsJobKind = iota
	jobJourneyEnded
)

type metricsJob struct {
	kind             metricsJobKind
	tenantID         uuid.UUID
	routeExecutionID uuid.UUID
	journeyID        uuid.UUID
}

// MetricsWorker processes GPS km computation jobs asynchronously (M11).
type MetricsWorker struct {
	computeExec    *ComputeRouteExecutionKmUseCase
	finalizeJourney *FinalizeJourneyVehicleKmUseCase
	ch             chan metricsJob
	sem            chan struct{}
	wg             sync.WaitGroup
}

func NewMetricsWorker(computeExec *ComputeRouteExecutionKmUseCase, finalizeJourney *FinalizeJourneyVehicleKmUseCase, queueSize int) *MetricsWorker {
	if queueSize < 1 {
		queueSize = 64
	}
	return &MetricsWorker{
		computeExec:     computeExec,
		finalizeJourney: finalizeJourney,
		ch:              make(chan metricsJob, queueSize),
		sem:             make(chan struct{}, 2),
	}
}

func (w *MetricsWorker) Start(ctx context.Context) {
	if w == nil {
		return
	}
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case job, ok := <-w.ch:
				if !ok {
					return
				}
				w.runJob(job)
			}
		}
	}()
}

func (w *MetricsWorker) Stop() {
	if w == nil {
		return
	}
	close(w.ch)
	w.wg.Wait()
}

func (w *MetricsWorker) EnqueueRouteExecutionEnded(_ context.Context, tenantID, routeExecutionID uuid.UUID) {
	w.enqueue(metricsJob{kind: jobRouteExecutionEnded, tenantID: tenantID, routeExecutionID: routeExecutionID})
}

func (w *MetricsWorker) EnqueueJourneyEnded(_ context.Context, tenantID, journeyID uuid.UUID) {
	w.enqueue(metricsJob{kind: jobJourneyEnded, tenantID: tenantID, journeyID: journeyID})
}

func (w *MetricsWorker) enqueue(job metricsJob) {
	if w == nil || w.computeExec == nil {
		return
	}
	select {
	case w.ch <- job:
	default:
		slog.Warn("telemetry metrics job dropped: queue full",
			"tenant_id", job.tenantID,
			"kind", job.kind,
		)
	}
}

func (w *MetricsWorker) runJob(job metricsJob) {
	select {
	case w.sem <- struct{}{}:
		defer func() { <-w.sem }()
	default:
		slog.Warn("telemetry metrics job skipped: worker busy", "tenant_id", job.tenantID)
		return
	}

	runCtx, cancel := context.WithTimeout(context.Background(), metricsWorkerTimeout)
	defer cancel()

	switch job.kind {
	case jobRouteExecutionEnded:
		if err := w.computeExec.Execute(runCtx, job.tenantID, job.routeExecutionID); err != nil {
			slog.Error("compute route execution km failed",
				"err", err,
				"tenant_id", job.tenantID,
				"route_execution_id", job.routeExecutionID,
			)
		}
	case jobJourneyEnded:
		if w.finalizeJourney == nil {
			return
		}
		if err := w.finalizeJourney.Execute(runCtx, job.tenantID, job.journeyID); err != nil {
			slog.Error("finalize journey vehicle km failed",
				"err", err,
				"tenant_id", job.tenantID,
				"journey_id", job.journeyID,
			)
		}
	}
}
