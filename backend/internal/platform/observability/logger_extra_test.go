package observability

import (
	"bytes"
	"log/slog"
	"testing"
)

func TestParseLevel_AcceptsKnownValues(t *testing.T) {
	cases := map[string]slog.Level{
		"debug":    slog.LevelDebug,
		"INFO":     slog.LevelInfo,
		"":         slog.LevelInfo,
		"warning":  slog.LevelWarn,
		"error":    slog.LevelError,
		"unknown":  slog.LevelInfo,
	}
	for raw, want := range cases {
		if got := parseLevel(raw); got != want {
			t.Errorf("parseLevel(%q)=%v want %v", raw, got, want)
		}
	}
}

func TestNewLogger_ProductionUsesSamplingHandler(t *testing.T) {
	var buf bytes.Buffer
	logger := NewLogger(&buf, Options{
		Environment:  "production",
		LogLevel:       "info",
		SampleRate:     0.0,
		IsProduction:   true,
	})
	logger.Info("sampled away", "correlation_id", "x")
	if buf.Len() != 0 {
		t.Fatalf("expected sampled info to drop, got %q", buf.String())
	}
	logger.Warn("always", "correlation_id", "x")
	if buf.Len() == 0 {
		t.Fatal("expected warn through sampling handler")
	}
}
