package middleware_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	chimiddleware "github.com/go-chi/chi/v5/middleware"

	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

func parseLogLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("invalid json log: %q err=%v", line, err)
		}
		out = append(out, m)
	}
	return out
}

func TestRequestLogger_TwoRequestsDistinctRequestIDs(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))

	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	h := chimiddleware.RequestID(chimiddleware.RealIP(platformmw.CorrelationID()(platformmw.RequestLogger(log)(inner))))

	srv := httptest.NewServer(h)
	defer srv.Close()

	_, _ = http.Get(srv.URL + "/a")
	_, _ = http.Get(srv.URL + "/b")

	lines := parseLogLines(t, &buf)
	var completions []map[string]any
	for _, m := range lines {
		if m["msg"] == "request completed" {
			completions = append(completions, m)
		}
	}
	if len(completions) < 2 {
		t.Fatalf("expected at least 2 access logs, got %+v", lines)
	}
	rid0, _ := completions[0]["request_id"].(string)
	rid1, _ := completions[1]["request_id"].(string)
	if rid0 == "" || rid1 == "" {
		t.Fatalf("empty request_id: %v %v", rid0, rid1)
	}
	if rid0 == rid1 {
		t.Fatalf("expected different request_id, both %q", rid0)
	}
}

func TestRequestLogger_PreservesClientXRequestID(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))

	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := chimiddleware.RequestID(chimiddleware.RealIP(platformmw.CorrelationID()(platformmw.RequestLogger(log)(inner))))

	srv := httptest.NewServer(h)
	defer srv.Close()

	const wantReq = "client-supplied-request-id"
	const wantCorr = "client-corr-id-01"
	req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Request-ID", wantReq)
	req.Header.Set("X-Correlation-ID", wantCorr)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if got := resp.Header.Get("X-Correlation-ID"); got != wantCorr {
		t.Fatalf("response X-Correlation-ID=%q want %q", got, wantCorr)
	}

	lines := parseLogLines(t, &buf)
	var found bool
	for _, m := range lines {
		if m["msg"] != "request completed" {
			continue
		}
		if m["request_id"] != wantReq {
			t.Fatalf("request_id=%v want %q", m["request_id"], wantReq)
		}
		if m["correlation_id"] != wantCorr {
			t.Fatalf("correlation_id=%v want %q", m["correlation_id"], wantCorr)
		}
		found = true
	}
	if !found {
		t.Fatal("no access log line")
	}
}

func TestRequestLogger_ContextLoggerMatchesAccessLine(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))

	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		platformmw.LoggerFromContext(r.Context()).Info("during request", "probe", 1)
		w.WriteHeader(http.StatusTeapot)
	})
	h := chimiddleware.RequestID(chimiddleware.RealIP(platformmw.CorrelationID()(platformmw.RequestLogger(log)(inner))))

	srv := httptest.NewServer(h)
	defer srv.Close()

	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusTeapot {
		t.Fatalf("status=%d", resp.StatusCode)
	}

	lines := parseLogLines(t, &buf)
	var duringID, completeID string
	for _, m := range lines {
		id, _ := m["request_id"].(string)
		switch m["msg"] {
		case "during request":
			duringID = id
		case "request completed":
			completeID = id
		}
	}
	if duringID == "" || completeID == "" {
		t.Fatalf("missing logs: during=%q complete=%q buf=%s", duringID, completeID, buf.String())
	}
	if duringID != completeID {
		t.Fatalf("request_id mismatch during=%q complete=%q", duringID, completeID)
	}
}
