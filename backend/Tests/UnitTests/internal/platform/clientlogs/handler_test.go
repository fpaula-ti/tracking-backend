package clientlogs_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/platform/clientlogs"
)

func TestPost_AcceptsValidBatch(t *testing.T) {
	var buf bytes.Buffer
	h := clientlogs.New(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))

	body, _ := json.Marshal(map[string]any{
		"service": "web",
		"entries": []map[string]any{{
			"level":          "error",
			"event":          "ui.crash",
			"msg":            "boom",
			"correlation_id": "client-corr-id-01",
		}},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/client-logs", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.Post(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(buf.String(), "client-corr-id-01") {
		t.Fatalf("expected correlation_id in log: %s", buf.String())
	}
}

func TestPost_RejectsInvalidService(t *testing.T) {
	h := clientlogs.New(slog.Default())
	body := []byte(`{"service":"unknown","entries":[{"level":"error","event":"x","msg":"y"}]}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/client-logs", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.Post(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestPost_DropsInfoAboveQuota(t *testing.T) {
	var buf bytes.Buffer
	h := clientlogs.New(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))

	entries := make([]map[string]any, 0, 8)
	for i := 0; i < 8; i++ {
		entries = append(entries, map[string]any{
			"level": "info",
			"event": "ui.noise",
			"msg":   "noise",
		})
	}
	body, _ := json.Marshal(map[string]any{"service": "web", "entries": entries})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/client-logs", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.Post(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d", rec.Code)
	}
	count := strings.Count(buf.String(), "ui.noise")
	if count != 5 {
		t.Fatalf("expected 5 info logs, got %d", count)
	}
}

func TestPost_RejectsInvalidJSON(t *testing.T) {
	h := clientlogs.New(slog.Default())
	req := httptest.NewRequest(http.MethodPost, "/api/v1/client-logs", strings.NewReader("{bad"))
	rec := httptest.NewRecorder()
	h.Post(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestPost_RejectsEmptyEntries(t *testing.T) {
	h := clientlogs.New(slog.Default())
	body := []byte(`{"service":"web","entries":[]}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/client-logs", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.Post(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestPost_RejectsTooManyEntries(t *testing.T) {
	h := clientlogs.New(slog.Default())
	entries := make([]map[string]any, 21)
	for i := range entries {
		entries[i] = map[string]any{"level": "error", "event": "e", "msg": "m"}
	}
	body, _ := json.Marshal(map[string]any{"service": "web", "entries": entries})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/client-logs", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.Post(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestPost_RejectsInvalidEntryFields(t *testing.T) {
	h := clientlogs.New(slog.Default())
	cases := []string{
		`{"service":"web","entries":[{"level":"debug","event":"x","msg":"y"}]}`,
		`{"service":"web","entries":[{"level":"error","event":"","msg":"y"}]}`,
		`{"service":"web","entries":[{"level":"error","event":"x","msg":""}]}`,
		`{"service":"web","entries":[{"level":"error","event":"x","msg":"y","correlation_id":"bad"}]}`,
	}
	for _, raw := range cases {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/client-logs", strings.NewReader(raw))
		rec := httptest.NewRecorder()
		h.Post(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body %s status=%d want 400", raw, rec.Code)
		}
	}
}

func TestPost_RejectsOversizedBody(t *testing.T) {
	h := clientlogs.New(slog.Default())
	body := bytes.Repeat([]byte("x"), 33*1024)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/client-logs", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.Post(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status=%d want 413", rec.Code)
	}
}

func TestPost_FlattensLargeContextMap(t *testing.T) {
	var buf bytes.Buffer
	h := clientlogs.New(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	ctxMap := make(map[string]any, 12)
	for i := 0; i < 12; i++ {
		ctxMap["k"+string(rune('a'+i))] = i
	}
	body, _ := json.Marshal(map[string]any{
		"service": "web",
		"entries": []map[string]any{{
			"level":   "error",
			"event":   "ui.crash",
			"msg":     "many keys",
			"context": ctxMap,
		}},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/client-logs", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.Post(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d", rec.Code)
	}
	if buf.Len() == 0 {
		t.Fatal("expected log output")
	}
}

func TestPost_EmitsContextAndTraceID(t *testing.T) {
	var buf bytes.Buffer
	h := clientlogs.New(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	body, _ := json.Marshal(map[string]any{
		"service": "mobile-passenger",
		"entries": []map[string]any{{
			"level":    "warn",
			"event":    "sync.failure",
			"msg":      "offline",
			"trace_id": "abc123trace",
			"context": map[string]any{
				"k1": "v1",
				"k2": 2,
			},
		}},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/client-logs", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.Post(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d", rec.Code)
	}
	out := buf.String()
	if !strings.Contains(out, "abc123trace") || !strings.Contains(out, "sync.failure") {
		t.Fatalf("unexpected log: %s", out)
	}
}

func TestPost_PreservesCorrelationFromContextWhenMissing(t *testing.T) {
	var buf bytes.Buffer
	h := clientlogs.New(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))

	body := []byte(`{"service":"mobile-driver","entries":[{"level":"error","event":"sync.failure","msg":"failed"}]}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/client-logs", bytes.NewReader(body))
	ctx := platformmw.WithCorrelationID(req.Context(), "ctx-corr-99")
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	h.Post(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d", rec.Code)
	}
	if !strings.Contains(buf.String(), "ctx-corr-99") {
		t.Fatalf("expected context correlation in log: %s", buf.String())
	}
}
