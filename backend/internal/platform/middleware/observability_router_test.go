package middleware_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"

	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/clientlogs"
	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

const testCorrelationHeader = "X-Correlation-ID"

func newObservabilityRouter(t *testing.T) (*httptest.Server, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))

	unauthorized := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		apierror.Unauthorized(w, "missing token")
	})

	r := chi.NewRouter()
	r.Use(chimiddleware.RequestID)
	r.Use(chimiddleware.RealIP)
	r.Use(platformmw.CorrelationID())
	r.Use(platformmw.OTelHTTP())
	r.Use(platformmw.RequestLogger(log))

	clientLogsH := clientlogs.New(log)
	r.Post("/api/v1/client-logs", clientLogsH.Post)
	r.Get("/api/v1/protected", unauthorized)

	return httptest.NewServer(r), &buf
}

func TestObservabilityRouter_EchoesCorrelationOn401(t *testing.T) {
	srv, logBuf := newObservabilityRouter(t)
	defer srv.Close()

	const want = "router-corr-401-test"
	req, err := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/protected", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(testCorrelationHeader, want)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status=%d want 401", resp.StatusCode)
	}
	if got := resp.Header.Get(testCorrelationHeader); got != want {
		t.Fatalf("response %s=%q want %q", testCorrelationHeader, got, want)
	}
	if !strings.Contains(logBuf.String(), want) {
		t.Fatalf("access log missing correlation_id %q: %s", want, logBuf.String())
	}
}

func TestObservabilityRouter_EchoesCorrelationOn400ClientLogs(t *testing.T) {
	srv, _ := newObservabilityRouter(t)
	defer srv.Close()

	const want = "router-corr-400-test"
	body := []byte(`{"service":"unknown","entries":[{"level":"error","event":"x","msg":"y"}]}`)
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/client-logs", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(testCorrelationHeader, want)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("status=%d body=%s", resp.StatusCode, b)
	}
	if got := resp.Header.Get(testCorrelationHeader); got != want {
		t.Fatalf("response %s=%q want %q", testCorrelationHeader, got, want)
	}

	var envelope map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	errObj, _ := envelope["error"].(map[string]any)
	if errObj == nil || errObj["code"] == nil {
		t.Fatalf("expected error envelope, got %v", envelope)
	}
}

func TestObservabilityRouter_ClientLogsSuccessEchoesCorrelation(t *testing.T) {
	srv, logBuf := newObservabilityRouter(t)
	defer srv.Close()

	const want = "router-corr-204-test"
	payload, _ := json.Marshal(map[string]any{
		"service": "web",
		"entries": []map[string]any{{
			"level":          "error",
			"event":          "ui.crash",
			"msg":            "probe",
			"correlation_id": want,
		}},
	})
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/client-logs", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(testCorrelationHeader, want)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	if got := resp.Header.Get(testCorrelationHeader); got != want {
		t.Fatalf("response %s=%q want %q", testCorrelationHeader, got, want)
	}
	if !strings.Contains(logBuf.String(), want) {
		t.Fatalf("expected correlation in logs: %s", logBuf.String())
	}
}
