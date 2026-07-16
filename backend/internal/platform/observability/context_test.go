package observability

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"
)

func TestErrorFields_BuildsGroup(t *testing.T) {
	attr := ErrorFields("VALIDATION_FAILED", "validation", "bad field")
	if attr.Key != "error" {
		t.Fatalf("key=%q want error", attr.Key)
	}
}

func TestContextFields_BuildsGroupFromPairs(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	logger.Info("probe", ContextFields("route_id", "abc", "count", 2))

	var m map[string]any
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	ctx, ok := m["context"].(map[string]any)
	if !ok {
		t.Fatalf("missing context group: %v", m)
	}
	if ctx["route_id"] != "abc" {
		t.Fatalf("route_id=%v", ctx["route_id"])
	}
	if ctx["count"] != float64(2) {
		t.Fatalf("count=%v", ctx["count"])
	}
}
