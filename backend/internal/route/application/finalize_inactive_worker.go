package application

import (
	"context"
	"log/slog"
	"time"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// FinalizeRouteDeactivationWorker moves routes from inactive_pending to inactive when safe (RN-08.14).
type FinalizeRouteDeactivationWorker struct {
	repo domain.RouteRepository
	exec domain.RouteExecutionReader
	mark *MarkRouteOperationalStatusUseCase
}

func NewFinalizeRouteDeactivationWorker(
	repo domain.RouteRepository,
	exec domain.RouteExecutionReader,
	mark *MarkRouteOperationalStatusUseCase,
) *FinalizeRouteDeactivationWorker {
	return &FinalizeRouteDeactivationWorker{repo: repo, exec: exec, mark: mark}
}

// Run blocks until ctx is cancelled, polling on interval.
func (w *FinalizeRouteDeactivationWorker) Run(ctx context.Context, interval time.Duration, logger *slog.Logger) {
	if interval < time.Second {
		interval = 60 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.runOnce(ctx, logger)
		}
	}
}

// RunOnce executes a single sweep (integration tests, manual triggers).
func (w *FinalizeRouteDeactivationWorker) RunOnce(ctx context.Context, logger *slog.Logger) {
	w.runOnce(ctx, logger)
}

func (w *FinalizeRouteDeactivationWorker) runOnce(ctx context.Context, logger *slog.Logger) {
	pending, err := w.repo.ListRoutesPendingInactive(ctx, 200)
	if err != nil {
		if logger != nil {
			logger.WarnContext(ctx, "finalize_inactive: list pending", "err", err)
		}
		return
	}
	for _, pr := range pending {
		inProg, err := w.exec.HasInProgress(ctx, pr.TenantID, pr.RouteID)
		if err != nil {
			if logger != nil {
				logger.WarnContext(ctx, "finalize_inactive: has_in_progress", "route_id", pr.RouteID, "err", err)
			}
			continue
		}
		if inProg {
			continue
		}
		if err := w.mark.Execute(ctx, MarkOperationalInput{
			TenantID: pr.TenantID,
			RouteID:  pr.RouteID,
			Target:   domain.OperationalInactive,
		}); err != nil && logger != nil {
			logger.WarnContext(ctx, "finalize_inactive: mark inactive", "route_id", pr.RouteID, "err", err)
		}
	}
}
