package clientlogs

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"

	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/observability"
)

const (
	maxBodyBytes    = 32 * 1024
	maxEntries      = 20
	maxInfoPerBatch = 5
	maxMsgLen       = 512
	maxEventLen     = 128
)

var allowedServices = map[string]struct{}{
	"web":              {},
	"mobile-driver":    {},
	"mobile-passenger": {},
}

// Handler ingests structured logs from web/mobile clients.
type Handler struct {
	logger *slog.Logger
}

func New(logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{logger: logger}
}

type ingestRequest struct {
	Service string       `json:"service"`
	Entries []logEntry   `json:"entries"`
}

type logEntry struct {
	Level         string         `json:"level"`
	Event         string         `json:"event"`
	Msg           string         `json:"msg"`
	CorrelationID string         `json:"correlation_id,omitempty"`
	TraceID       string         `json:"trace_id,omitempty"`
	Context       map[string]any `json:"context,omitempty"`
}

// Post handles POST /api/v1/client-logs.
func (h *Handler) Post(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	defer r.Body.Close()

	raw, err := io.ReadAll(r.Body)
	if err != nil {
		if isMaxBytesError(err) {
			apierror.JSON(w, http.StatusRequestEntityTooLarge, map[string]any{
				"error": map[string]any{"code": "PAYLOAD_TOO_LARGE", "message": "request body too large"},
			})
			return
		}
		apierror.BadRequest(w, "invalid request body", nil)
		return
	}

	var req ingestRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		apierror.BadRequest(w, "invalid JSON", nil)
		return
	}
	if _, ok := allowedServices[req.Service]; !ok {
		apierror.BadRequestWithCode(w, "VALIDATION_ERROR", "invalid service", nil)
		return
	}
	if len(req.Entries) == 0 || len(req.Entries) > maxEntries {
		apierror.BadRequestWithCode(w, "VALIDATION_ERROR", "entries must contain 1..20 items", nil)
		return
	}

	infoCount := 0
	for _, e := range req.Entries {
		if err := validateEntry(e); err != nil {
			apierror.BadRequestWithCode(w, "VALIDATION_ERROR", err.Error(), nil)
			return
		}
		level := parseLevel(e.Level)
		if level == slog.LevelInfo {
			infoCount++
			if infoCount > maxInfoPerBatch {
				continue
			}
		}
		h.emit(r, req.Service, e, level)
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) emit(r *http.Request, service string, e logEntry, level slog.Level) {
	correlationID := e.CorrelationID
	if correlationID == "" {
		correlationID = platformmw.CorrelationIDFromContext(r.Context())
	}
	attrs := []slog.Attr{
		slog.String("service", service),
		slog.String("module", "client"),
		slog.String("event", e.Event),
		slog.String("correlation_id", correlationID),
	}
	if e.TraceID != "" {
		attrs = append(attrs, slog.String("trace_id", e.TraceID))
	}
	if tid, ok := platformmw.TenantIDFromContextOK(r.Context()); ok {
		attrs = append(attrs, slog.String("tenant_id", tid.String()))
	}
	if uid, ok := platformmw.UserIDFromContextOK(r.Context()); ok {
		attrs = append(attrs, slog.String("user_id", uid.String()))
	}
	if len(e.Context) > 0 {
		attrs = append(attrs, observability.ContextFields(flattenContext(e.Context)...))
	}
	h.logger.LogAttrs(r.Context(), level, e.Msg, attrs...)
}

func flattenContext(m map[string]any) []any {
	if len(m) > 10 {
		// cap context keys to avoid oversized logs
		trimmed := make(map[string]any, 10)
		n := 0
		for k, v := range m {
			if n >= 10 {
				break
			}
			trimmed[k] = v
			n++
		}
		m = trimmed
	}
	out := make([]any, 0, len(m)*2)
	for k, v := range m {
		out = append(out, k, v)
	}
	return out
}

func validateEntry(e logEntry) error {
	if e.Event == "" || len(e.Event) > maxEventLen {
		return errString("invalid event")
	}
	if e.Msg == "" || len(e.Msg) > maxMsgLen {
		return errString("invalid msg")
	}
	switch strings.ToLower(e.Level) {
	case "info", "warn", "error":
	default:
		return errString("invalid level")
	}
	if e.CorrelationID != "" && !platformmw.IsValidCorrelationID(e.CorrelationID) {
		return errString("invalid correlation_id")
	}
	return nil
}

type errString string

func (e errString) Error() string { return string(e) }

func parseLevel(raw string) slog.Level {
	switch strings.ToLower(raw) {
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func isMaxBytesError(err error) bool {
	return strings.Contains(err.Error(), "http: request body too large")
}
