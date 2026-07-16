package application

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

const generationProcessTimeout = 15 * time.Minute

// InProcessGenerationRunner runs simulation generation in a background goroutine (D2).
type InProcessGenerationRunner struct {
	generate *GenerateSimulationUseCase
	sem      chan struct{}
}

func NewInProcessGenerationRunner(generate *GenerateSimulationUseCase) *InProcessGenerationRunner {
	return &InProcessGenerationRunner{
		generate: generate,
		sem:      make(chan struct{}, 1),
	}
}

func (r *InProcessGenerationRunner) EnqueueGeneration(_ context.Context, tenantID, simulationID uuid.UUID) error {
	if r == nil || r.generate == nil {
		return errors.New("nil in-process generation runner")
	}
	go func() {
		select {
		case r.sem <- struct{}{}:
			defer func() { <-r.sem }()
		default:
			slog.Warn(
				"simulation generation not started: another job is running",
				"simulation_id", simulationID,
				"tenant_id", tenantID,
			)
			return
		}
		runCtx, cancel := context.WithTimeout(context.Background(), generationProcessTimeout)
		defer cancel()
		if err := r.generate.Run(runCtx, tenantID, simulationID); err != nil {
			slog.Error(
				"simulation generation failed",
				"err", err,
				"simulation_id", simulationID,
				"tenant_id", tenantID,
			)
		}
	}()
	return nil
}
