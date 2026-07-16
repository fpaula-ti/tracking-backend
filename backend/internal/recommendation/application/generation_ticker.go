package application

import (
	"context"
	"time"
)

// GenerationTicker periodically runs insight generation (D1).
type GenerationTicker struct {
	uc       *GenerateInsightsUseCase
	interval time.Duration
	stop     chan struct{}
}

func NewGenerationTicker(uc *GenerateInsightsUseCase, interval time.Duration) *GenerationTicker {
	if interval <= 0 {
		interval = 24 * time.Hour
	}
	return &GenerationTicker{uc: uc, interval: interval, stop: make(chan struct{})}
}

func (t *GenerationTicker) Start(ctx context.Context) {
	if t == nil || t.uc == nil {
		return
	}
	ticker := time.NewTicker(t.interval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.stop:
				return
			case <-ticker.C:
				_, _ = t.RunOnce(ctx)
			}
		}
	}()
}

func (t *GenerationTicker) Stop() {
	if t == nil {
		return
	}
	select {
	case <-t.stop:
	default:
		close(t.stop)
	}
}

func (t *GenerationTicker) RunOnce(ctx context.Context) (int, error) {
	if t == nil || t.uc == nil {
		return 0, nil
	}
	return t.uc.RunForAllTenants(ctx, time.Now().UTC())
}
