package handler

import (
	"encoding/json"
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

type dataEnvelope struct {
	Data struct {
		Type       string          `json:"type"`
		Attributes json.RawMessage `json:"attributes"`
	} `json:"data"`
}

type dismissAttrs struct {
	Note string `json:"note"`
}

type snoozeAttrs struct {
	SnoozeUntil string `json:"snooze_until"`
}

type typeRouteSnoozeAttrs struct {
	InsightType string `json:"insight_type"`
	RouteID     string `json:"route_id"`
	SnoozeUntil string `json:"snooze_until"`
}

func (h *Handler) listInsights(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.listUC == nil {
		apierror.InternalServerError(w)
		return
	}
	tenantID := middleware.TenantIDFromContext(r.Context())
	p := pagination.ParseParams(r)
	insightType, err := parseOptionalInsightType(r.URL.Query().Get("insight_type"))
	if err != nil {
		apierror.BadRequest(w, err.Error(), nil)
		return
	}
	severity, err := parseOptionalSeverity(r.URL.Query().Get("severity"))
	if err != nil {
		apierror.BadRequest(w, err.Error(), nil)
		return
	}
	out, err := h.listUC.Execute(r.Context(), recapp.ListInsightsInput{
		TenantID: tenantID,
		Filter: domain.InsightFilter{
			InsightType:      insightType,
			Severity:         severity,
			IncludeDismissed: parseIncludeDismissed(r),
			Page:             p.Page,
			PerPage:          p.PerPage,
		},
	})
	if err != nil {
		h.handleErr(w, err)
		return
	}
	writeInsightList(w, out.Items, int(out.Total), p)
}

func (h *Handler) getInsight(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.getUC == nil {
		apierror.InternalServerError(w)
		return
	}
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "insightId"))
	if err != nil {
		apierror.BadRequest(w, "invalid insight id", nil)
		return
	}
	ins, err := h.getUC.Execute(r.Context(), tenantID, id)
	if err != nil {
		h.handleErr(w, err)
		return
	}
	writeInsight(w, http.StatusOK, ins)
}

func (h *Handler) dismissInsight(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.dismissUC == nil {
		apierror.InternalServerError(w)
		return
	}
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "insightId"))
	if err != nil {
		apierror.BadRequest(w, "invalid insight id", nil)
		return
	}
	note := ""
	if r.ContentLength > 0 {
		var body dataEnvelope
		if err := json.NewDecoder(r.Body).Decode(&body); err == nil && len(body.Data.Attributes) > 0 {
			var attrs dismissAttrs
			_ = json.Unmarshal(body.Data.Attributes, &attrs)
			note = attrs.Note
		}
	}
	ins, err := h.dismissUC.Execute(r.Context(), recapp.DismissInsightInput{
		TenantID: tenantID, InsightID: id, UserID: userID, Note: note,
	})
	if err != nil {
		h.handleErr(w, err)
		return
	}
	writeInsight(w, http.StatusOK, ins)
}

func (h *Handler) snoozeInsight(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.snoozeUC == nil {
		apierror.InternalServerError(w)
		return
	}
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "insightId"))
	if err != nil {
		apierror.BadRequest(w, "invalid insight id", nil)
		return
	}
	var body dataEnvelope
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	if body.Data.Type != "recommendation_snooze" {
		apierror.BadRequest(w, "data.type must be recommendation_snooze", nil)
		return
	}
	var attrs snoozeAttrs
	if err := json.Unmarshal(body.Data.Attributes, &attrs); err != nil || attrs.SnoozeUntil == "" {
		apierror.BadRequest(w, "snooze_until is required", nil)
		return
	}
	until, err := time.Parse(time.RFC3339, attrs.SnoozeUntil)
	if err != nil {
		apierror.BadRequest(w, "snooze_until must be ISO8601", nil)
		return
	}
	ins, err := h.snoozeUC.Execute(r.Context(), recapp.SnoozeInsightInput{
		TenantID: tenantID, InsightID: id, UserID: userID, SnoozeUntil: until,
	})
	if err != nil {
		h.handleErr(w, err)
		return
	}
	writeInsight(w, http.StatusOK, ins)
}

func (h *Handler) upsertTypeRouteSnooze(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.typeSnoozeUC == nil {
		apierror.InternalServerError(w)
		return
	}
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	var body dataEnvelope
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	if body.Data.Type != "recommendation_type_route_snooze" {
		apierror.BadRequest(w, "data.type must be recommendation_type_route_snooze", nil)
		return
	}
	var attrs typeRouteSnoozeAttrs
	if err := json.Unmarshal(body.Data.Attributes, &attrs); err != nil {
		apierror.BadRequest(w, "invalid attributes", nil)
		return
	}
	routeID, err := uuid.Parse(attrs.RouteID)
	if err != nil {
		apierror.BadRequest(w, "invalid route_id", nil)
		return
	}
	until, err := time.Parse(time.RFC3339, attrs.SnoozeUntil)
	if err != nil {
		apierror.BadRequest(w, "snooze_until must be ISO8601", nil)
		return
	}
	if err := h.typeSnoozeUC.Execute(r.Context(), recapp.UpsertTypeRouteSnoozeInput{
		TenantID: tenantID, InsightType: domain.InsightType(attrs.InsightType),
		RouteID: routeID, SnoozeUntil: until, UserID: userID,
	}); err != nil {
		h.handleErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusCreated, map[string]any{
		"type": "recommendation_type_route_snooze",
		"attributes": map[string]any{
			"insight_type": attrs.InsightType,
			"route_id":     routeID.String(),
			"snooze_until": until.UTC().Format(time.RFC3339),
		},
	})
}

func (h *Handler) runGeneration(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.generateUC == nil {
		apierror.InternalServerError(w)
		return
	}
	count, err := h.generateUC.RunForAllTenants(r.Context(), time.Now().UTC())
	if err != nil {
		h.handleErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, map[string]any{
		"type": "recommendation_generation_result",
		"attributes": map[string]any{
			"generated_count": count,
		},
	})
}
