package routeoptimization

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// Worker is deliberately independent from cmd/api. It can be horizontally scaled;
// PostgreSQL leasing guarantees that a study is processed once at a time.
type Worker struct {
	repo     *Repository
	solver   Solver
	workerID string
	poll     time.Duration
}

func NewWorker(repo *Repository, solver Solver, workerID string) *Worker {
	return &Worker{repo: repo, solver: solver, workerID: workerID, poll: 2 * time.Second}
}

func (w *Worker) Run(ctx context.Context) error {
	if w == nil || w.repo == nil || w.solver == nil {
		return errors.New("route optimization worker is not configured")
	}
	ticker := time.NewTicker(w.poll)
	defer ticker.Stop()
	for {
		if err := w.RunOnce(ctx); err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("route optimization job failed", "worker", w.workerID, "err", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (w *Worker) RunOnce(ctx context.Context) error {
	studyID, err := w.repo.ClaimNext(ctx, w.workerID)
	if err != nil || studyID.String() == "00000000-0000-0000-0000-000000000000" {
		return err
	}
	problem, err := w.repo.LoadProblem(ctx, studyID)
	if err != nil {
		_ = w.repo.MarkFailed(ctx, studyID, err)
		return err
	}
	result, err := w.solver.Solve(ctx, problem)
	if err != nil {
		_ = w.repo.MarkFailed(ctx, studyID, err)
		return err
	}
	if err = w.repo.SaveResult(ctx, problem, result); err != nil {
		_ = w.repo.MarkFailed(ctx, studyID, err)
		return err
	}
	return nil
}
