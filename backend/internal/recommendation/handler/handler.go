package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	recapp "github.com/FlavioVilaca/tracking/internal/recommendation/application"
	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/platform/pagination"
)

const recommendationInsightType = "recommendation_insight"

// Handler exposes `/recommendations/*` (module 15).
type Handler struct {
	listUC      *recapp.ListInsightsUseCase
	getUC       *recapp.GetInsightUseCase
	dismissUC   *recapp.DismissInsightUseCase
	snoozeUC    *recapp.SnoozeInsightUseCase
	typeSnoozeUC *recapp.UpsertTypeRouteSnoozeUseCase
	generateUC  *recapp.GenerateInsightsUseCase
	perm        middleware.PermissionCache
}

func New(
	listUC *recapp.ListInsightsUseCase,
	getUC *recapp.GetInsightUseCase,
	dismissUC *recapp.DismissInsightUseCase,
	snoozeUC *recapp.SnoozeInsightUseCase,
	typeSnoozeUC *recapp.UpsertTypeRouteSnoozeUseCase,
	generateUC *recapp.GenerateInsightsUseCase,
	perm middleware.PermissionCache,
) *Handler {
	return &Handler{
		listUC: listUC, getUC: getUC, dismissUC: dismissUC,
		snoozeUC: snoozeUC, typeSnoozeUC: typeSnoozeUC, generateUC: generateUC,
		perm: perm,
	}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	read := middleware.RequirePermission("recommendation.read", h.perm)
	r.With(read).Get("/", h.listInsights)
	r.With(read).Get("/{insightId}", h.getInsight)
	r.With(read).Post("/{insightId}/dismiss", h.dismissInsight)
	r.With(read).Post("/{insightId}/snooze", h.snoozeInsight)
	r.With(read).Post("/snoozes", h.upsertTypeRouteSnooze)
	return r
}

func (h *Handler) InternalRoutes() http.Handler {
	r := chi.NewRouter()
	r.With(middleware.RequirePermission("recommendation.read", h.perm)).Post("/run-generation", h.runGeneration)
	return r
}

func (h *Handler) handleErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrInsightNotFound):
		apierror.NotFound(w, "insight not found")
	case errors.Is(err, domain.ErrSnoozeInPast):
		apierror.BadRequestWithCode(w, "SNOOZE_IN_PAST", err.Error(), nil)
	case errors.Is(err, domain.ErrInvalidInsightType),
		errors.Is(err, domain.ErrRouteIDRequired):
		apierror.BadRequest(w, err.Error(), nil)
	default:
		apierror.Handle(w, err)
	}
}

func writeInsight(w http.ResponseWriter, status int, ins domain.Insight) {
	apierror.JSONData(w, status, map[string]any{
		"type":       recommendationInsightType,
		"attributes": insightToAttrs(ins),
	})
}

func insightToAttrs(ins domain.Insight) map[string]any {
	attrs := map[string]any{
		"id":            ins.ID.String(),
		"tenant_id":     ins.TenantID.String(),
		"insight_type":  string(ins.InsightType),
		"severity":      string(ins.Severity),
		"title":         ins.Title,
		"summary":       ins.Summary,
		"context":       json.RawMessage(ins.Context),
		"valid_from":    ins.ValidFrom.UTC().Format(time.RFC3339),
		"valid_until":   ins.ValidUntil.UTC().Format(time.RFC3339),
		"batch_job_id":  ins.BatchJobID,
		"created_at":    ins.CreatedAt.UTC().Format(time.RFC3339),
	}
	if len(ins.RelatedRouteIDs) > 0 {
		attrs["related_route_ids"] = uuidSliceToStrings(ins.RelatedRouteIDs)
	}
	if ins.EstimatedImpactScore != nil {
		attrs["estimated_impact_score"] = *ins.EstimatedImpactScore
	}
	if ins.DismissedAt != nil {
		attrs["dismissed_at"] = ins.DismissedAt.UTC().Format(time.RFC3339)
	}
	if ins.DismissedBy != nil {
		attrs["dismissed_by"] = ins.DismissedBy.String()
	}
	if ins.SnoozeUntil != nil {
		attrs["snooze_until"] = ins.SnoozeUntil.UTC().Format(time.RFC3339)
	}
	if ins.SnoozedBy != nil {
		attrs["snoozed_by"] = ins.SnoozedBy.String()
	}
	return attrs
}

func uuidSliceToStrings(ids []uuid.UUID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}

func parseOptionalInsightType(raw string) (*domain.InsightType, error) {
	if raw == "" {
		return nil, nil
	}
	t := domain.InsightType(raw)
	if !domain.IsValidInsightType(t) {
		return nil, domain.ErrInvalidInsightType
	}
	return &t, nil
}

func parseOptionalSeverity(raw string) (*domain.Severity, error) {
	if raw == "" {
		return nil, nil
	}
	s := domain.Severity(raw)
	if !domain.IsValidSeverity(s) {
		return nil, domain.ErrInvalidSeverity
	}
	return &s, nil
}

func parseIncludeDismissed(r *http.Request) bool {
	v := r.URL.Query().Get("include_dismissed")
	return v == "true" || v == "1"
}

func listItemEnvelope(ins domain.Insight) map[string]any {
	return map[string]any{
		"type":       recommendationInsightType,
		"attributes": insightToAttrs(ins),
	}
}

func writeInsightList(w http.ResponseWriter, items []domain.Insight, total int, p pagination.Params) {
	data := make([]map[string]any, len(items))
	for i, ins := range items {
		data[i] = listItemEnvelope(ins)
	}
	apierror.JSON(w, http.StatusOK, pagination.NewResult(data, total, p))
}
