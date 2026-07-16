package observability

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"

	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

func TestLogEvent_IncludesCorrelationAndModule(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	ctx := platformmw.WithCorrelationID(context.Background(), "log-event-corr-01")

	LogEvent(ctx, logger, slog.LevelInfo, "auth", EventAuthLoginFailed, "login failed")

	if !strings.Contains(buf.String(), "log-event-corr-01") {
		t.Fatalf("missing correlation_id: %s", buf.String())
	}
	var m map[string]any
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if m["event"] != EventAuthLoginFailed {
		t.Fatalf("event=%v", m["event"])
	}
	if m["module"] != "auth" {
		t.Fatalf("module=%v", m["module"])
	}
}

func TestLogEvent_IncludesTenantWhenPresent(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	tenantID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	ctx := platformmw.WithTenantID(context.Background(), tenantID)

	LogEvent(ctx, logger, slog.LevelWarn, "import", EventImportJobFailed, "failed")

	if !strings.Contains(buf.String(), tenantID.String()) {
		t.Fatalf("missing tenant_id: %s", buf.String())
	}
}
