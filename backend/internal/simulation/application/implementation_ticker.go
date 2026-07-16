package application

import (
	"context"
	"time"
)

// ImplementationTicker periodically runs due simulation implementations (RN-14.8).
type ImplementationTicker struct {
	uc       *ImplementDueSimulationsUseCase
	interval time.Duration
	stop     chan struct{}
}

func NewImplementationTicker(uc *ImplementDueSimulationsUseCase, interval time.Duration) *ImplementationTicker {
	if interval <= 0 {
		interval = 24 * time.Hour
	}
	return &ImplementationTicker{uc: uc, interval: interval, stop: make(chan struct{})}
}

func (t *ImplementationTicker) Start(ctx context.Context) {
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
				today := time.Now().UTC()
				_ = t.uc.RunOnce(ctx, today)
			}
		}
	}()
}

func (t *ImplementationTicker) Stop() {
	if t == nil {
		return
	}
	select {
	case <-t.stop:
	default:
		close(t.stop)
	}
}

func (t *ImplementationTicker) RunOnce(ctx context.Context) error {
	if t == nil || t.uc == nil {
		return nil
	}
	return t.uc.RunOnce(ctx, time.Now().UTC())
}
