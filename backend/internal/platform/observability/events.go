package observability

import (
	"context"
	"log/slog"

	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

// Stable event keys for INFO-level catalogued logs.
const (
	EventServerStarted            = "server.started"
	EventServerStopped            = "server.stopped"
	EventMigrationApplied         = "migration.applied"
	EventTelemetryPartitionCreated = "telemetry.partition.created"
	EventTelemetryPartitionDropped = "telemetry.partition.dropped"

	EventAuthLoginSucceeded      = "auth.login.succeeded"
	EventAuthLoginFailed         = "auth.login.failed"
	EventAuthTokenRefreshFailed  = "auth.token.refresh_failed"
	EventAuthLockout             = "auth.lockout"

	EventRouteExecutionStarted   = "route_execution.started"
	EventRouteExecutionCompleted = "route_execution.completed"
	EventRouteExecutionFailed    = "route_execution.failed"

	EventImportJobCompleted = "import.job.completed"
	EventImportJobFailed    = "import.job.failed"

	EventConsolidationStarted   = "consolidation.started"
	EventConsolidationCompleted = "consolidation.completed"
	EventConsolidationFailed    = "consolidation.failed"

	EventSimulationImplemented = "simulation.implemented"

	EventHTTPRequestCompleted = "http.request.completed"
)

// LogEvent emits a structured log line with the standard envelope fields.
func LogEvent(ctx context.Context, logger *slog.Logger, level slog.Level, module, event, msg string, attrs ...slog.Attr) {
	if logger == nil {
		logger = slog.Default()
	}
	base := []slog.Attr{
		slog.String("event", event),
		slog.String("service", defaultService),
		slog.String("env", defaultEnv),
		slog.String("module", module),
	}
	if id := platformmw.CorrelationIDFromContext(ctx); id != "" {
		base = append(base, slog.String("correlation_id", id))
	}
	base = append(base, TraceFields(ctx)...)
	if tid, ok := platformmw.TenantIDFromContextOK(ctx); ok {
		base = append(base, slog.String("tenant_id", tid.String()))
	}
	if uid, ok := platformmw.UserIDFromContextOK(ctx); ok {
		base = append(base, slog.String("user_id", uid.String()))
	}
	base = append(base, attrs...)
	logger.LogAttrs(ctx, level, msg, base...)
}
