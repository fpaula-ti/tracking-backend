package observability

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

func TestSamplingHandler_DropsSampledInfoInProduction(t *testing.T) {
	var buf bytes.Buffer
	base := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})
	logger := slog.New(newSamplingHandler(base, 0.0, true))

	logger.Info("should drop", "correlation_id", "test-corr-01")
	if strings.TrimSpace(buf.String()) != "" {
		t.Fatalf("expected no output with sample rate 0, got %q", buf.String())
	}
}

func TestSamplingHandler_PassesWarnAndErrorInProduction(t *testing.T) {
	var buf bytes.Buffer
	base := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})
	logger := slog.New(newSamplingHandler(base, 0.0, true))

	logger.Warn("warn always", "correlation_id", "x")
	if buf.Len() == 0 {
		t.Fatal("expected warn log")
	}
	buf.Reset()
	logger.Error("error always", "correlation_id", "x")
	if buf.Len() == 0 {
		t.Fatal("expected error log")
	}
}

func TestSamplingHandler_PassesAllInfoInDevelopment(t *testing.T) {
	var buf bytes.Buffer
	base := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})
	logger := slog.New(newSamplingHandler(base, 0.0, false))

	logger.Info("dev info", "correlation_id", "x")
	if buf.Len() == 0 {
		t.Fatal("expected info log in dev")
	}
}

func TestSamplingHandler_SamplesInfoInProductionByRate(t *testing.T) {
	var buf bytes.Buffer
	base := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})
	logger := slog.New(newSamplingHandler(base, 1.0, true))

	logger.Info("always pass", "correlation_id", "corr-sample-01")
	if buf.Len() == 0 {
		t.Fatal("expected info with sample rate 1.0")
	}
}

func TestSamplingHandler_WithAttrsAndGroup(t *testing.T) {
	var buf bytes.Buffer
	base := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})
	h := newSamplingHandler(base, 1.0, false)
	withAttrs := h.WithAttrs([]slog.Attr{slog.String("extra", "1")})
	withGroup := withAttrs.WithGroup("g")
	logger := slog.New(withGroup)
	logger.Info("grouped", "correlation_id", "x")
	if buf.Len() == 0 {
		t.Fatal("expected log through wrapped handler")
	}
}

func TestNewLogger_UsesTsKey(t *testing.T) {
	var buf bytes.Buffer
	logger := NewLogger(&buf, Options{Environment: "test", LogLevel: "info"})
	logger.Info("hello")
	var m map[string]any
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if _, ok := m["ts"]; !ok {
		t.Fatalf("expected ts key, got keys %v", m)
	}
	if _, ok := m["time"]; ok {
		t.Fatal("time key should be renamed to ts")
	}
	_ = context.Background()
}
