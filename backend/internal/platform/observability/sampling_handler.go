package observability

import (
	"context"
	"hash/fnv"
	"log/slog"
	"math/rand"
)

// samplingHandler wraps a slog.Handler and drops sampled INFO records in production.
type samplingHandler struct {
	inner        slog.Handler
	sampleRate   float64
	isProduction bool
}

func newSamplingHandler(inner slog.Handler, sampleRate float64, isProduction bool) *samplingHandler {
	return &samplingHandler{
		inner:        inner,
		sampleRate:   sampleRate,
		isProduction: isProduction,
	}
}

func (h *samplingHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h *samplingHandler) Handle(ctx context.Context, r slog.Record) error {
	if h.shouldDrop(r) {
		return nil
	}
	return h.inner.Handle(ctx, r)
}

func (h *samplingHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &samplingHandler{
		inner:        h.inner.WithAttrs(attrs),
		sampleRate:   h.sampleRate,
		isProduction: h.isProduction,
	}
}

func (h *samplingHandler) WithGroup(name string) slog.Handler {
	return &samplingHandler{
		inner:        h.inner.WithGroup(name),
		sampleRate:   h.sampleRate,
		isProduction: h.isProduction,
	}
}

func (h *samplingHandler) shouldDrop(r slog.Record) bool {
	if !h.isProduction {
		return false
	}
	if r.Level < slog.LevelInfo || r.Level > slog.LevelInfo {
		return false
	}
	return !shouldSample(correlationIDFromRecord(r), h.sampleRate)
}

func correlationIDFromRecord(r slog.Record) string {
	var id string
	r.Attrs(func(a slog.Attr) bool {
		if a.Key == "correlation_id" {
			id = a.Value.String()
			return false
		}
		return true
	})
	return id
}

func shouldSample(correlationID string, rate float64) bool {
	if rate >= 1 {
		return true
	}
	if rate <= 0 {
		return false
	}
	if correlationID == "" {
		return rand.Float64() < rate
	}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(correlationID))
	bucket := float64(hash.Sum32()%10_000) / 10_000
	return bucket < rate
}
