// route-optimization-worker is deployed independently from cmd/api.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/platform/config"
	optimization "github.com/FlavioVilaca/tracking/internal/routeoptimization"
)

func main() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		slog.Error("DATABASE_URL is required")
		os.Exit(1)
	}
	vroomURL := os.Getenv("VROOM_BASE_URL")
	if vroomURL == "" {
		vroomURL = "http://localhost:3001"
	}
	pool, err := pgxpool.New(context.Background(), config.NormalizeDatabaseURLForPgx(databaseURL))
	if err != nil {
		slog.Error("create optimization db pool", "err", err)
		os.Exit(1)
	}
	defer pool.Close()
	workerID := os.Getenv("ROUTE_OPTIMIZATION_WORKER_ID")
	if workerID == "" {
		workerID = "route-optimization-worker"
	}
	worker := optimization.NewWorker(optimization.NewRepository(pool), optimization.NewVROOMClient(vroomURL), workerID)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := worker.Run(ctx); err != nil && err != context.Canceled {
		slog.Error("optimization worker stopped", "err", err)
		os.Exit(1)
	}
}
