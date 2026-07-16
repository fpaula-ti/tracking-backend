package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/platform/pagination"
	"github.com/FlavioVilaca/tracking/internal/route/application"
	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// ExecutionRoutes mounts GET/POST under /api/v1/route-generation-executions.
func (h *RouteHandler) ExecutionRoutes() http.Handler {
	r := chi.NewRouter()
	pGen := middleware.RequirePermission("route.generate", h.permCache)
	r.With(pGen).Get("/", h.listRouteGenerationExecutions)
	r.With(pGen).Get("/{executionId}", h.getRouteGenerationExecution)
	r.With(pGen).Post("/{executionId}/regenerate", h.regenerateRouteGenerationExecution)
	return r
}

type generateRoutesBody struct {
	ClientID     string   `json:"client_id"`
	Mode         string   `json:"mode"`
	PassengerIDs []string `json:"passenger_ids"`
	VehicleID    string   `json:"vehicle_id"`
}

type bulkRouteIDsBody struct {
	RouteIDs []string `json:"route_ids"`
}

type reorderStopsBody struct {
	PickupPointIDs []string `json:"pickup_point_ids"`
}

func executionJSON(e *domain.RouteGenerationExecution) map[string]any {
	m := map[string]any{
		"id":         e.ID.String(),
		"tenant_id":  e.TenantID.String(),
		"created_by": e.CreatedBy.String(),
		"status":     string(e.Status),
		"created_at": e.CreatedAt.UTC().Format(timeRFC3339Nano),
		"updated_at": e.UpdatedAt.UTC().Format(timeRFC3339Nano),
	}
	if e.ClientID != nil {
		m["client_id"] = e.ClientID.String()
	} else {
		m["client_id"] = nil
	}
	return m
}

func (h *RouteHandler) generateRoutes(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	var body generateRoutesBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	cid, err := uuid.Parse(strings.TrimSpace(body.ClientID))
	if err != nil {
		apierror.BadRequest(w, "invalid client_id", nil)
		return
	}
	mode := domain.GenerateMode(strings.TrimSpace(body.Mode))
	if !mode.Valid() {
		apierror.BadRequestWithCode(w, "VALIDATION_ERROR", "mode must be create or redistribute", nil)
		return
	}
	var pids []uuid.UUID
	for _, raw := range body.PassengerIDs {
		id, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil {
			apierror.BadRequest(w, "invalid passenger_id", nil)
			return
		}
		pids = append(pids, id)
	}
	var vid *uuid.UUID
	if strings.TrimSpace(body.VehicleID) != "" {
		parsed, err := uuid.Parse(strings.TrimSpace(body.VehicleID))
		if err != nil {
			apierror.BadRequest(w, "invalid vehicle_id", nil)
			return
		}
		vid = &parsed
	}
	out, err := h.generateRoutesUC.Execute(r.Context(), application.GenerateRoutesInput{
		TenantID:     tenantID,
		UserID:       userID,
		ClientID:     cid,
		Mode:         mode,
		PassengerIDs: pids,
		VehicleID:    vid,
	})
	if err != nil {
		h.handleErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusCreated, executionJSON(&out.Execution))
}

func (h *RouteHandler) listRouteGenerationExecutions(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	if page <= 0 {
		page = 1
	}
	perPage, _ := strconv.Atoi(q.Get("per_page"))
	if perPage <= 0 {
		perPage = 20
	}
	if perPage > 100 {
		perPage = 100
	}
	var st *domain.RouteGenerationExecutionStatus
	if s := strings.TrimSpace(q.Get("status")); s != "" {
		es := domain.RouteGenerationExecutionStatus(s)
		if !es.Valid() {
			apierror.BadRequest(w, "invalid status; allowed: pending, closed", nil)
			return
		}
		st = &es
	}
	out, err := h.listExecUC.Execute(r.Context(), application.ListRouteGenerationExecutionsInput{
		TenantID: tenantID,
		Status:   st,
		Page:     page,
		Limit:    perPage,
	})
	if err != nil {
		h.handleErr(w, err)
		return
	}
	items := make([]map[string]any, 0, len(out.Items))
	for i := range out.Items {
		items = append(items, executionJSON(&out.Items[i]))
	}
	totalPages := out.Total / perPage
	if out.Total%perPage != 0 {
		totalPages++
	}
	if totalPages == 0 {
		totalPages = 1
	}
	apierror.JSON(w, http.StatusOK, map[string]any{
		"data": items,
		"meta": pagination.Meta{
			Page:       page,
			PerPage:    perPage,
			Total:      out.Total,
			TotalPages: totalPages,
		},
	})
}

func (h *RouteHandler) getRouteGenerationExecution(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	eid, ok := parseUUID(w, chi.URLParam(r, "executionId"))
	if !ok {
		return
	}
	detail, err := h.getExecUC.Execute(r.Context(), tenantID, eid)
	if err != nil {
		h.handleErr(w, err)
		return
	}
	links := make([]map[string]any, 0, len(detail.Links))
	for i := range detail.Links {
		lk := detail.Links[i]
		item := map[string]any{
			"route_id":    lk.RouteID.String(),
			"link_status": string(lk.LinkStatus),
		}
		if lk.Route != nil {
			item["route"] = routeCoreJSON(lk.Route)
		} else {
			item["route"] = nil
		}
		links = append(links, item)
	}
	m := executionJSON(&detail.Execution)
	m["routes"] = links
	apierror.JSONData(w, http.StatusOK, m)
}

func (h *RouteHandler) regenerateRouteGenerationExecution(w http.ResponseWriter, r *http.Request) {
	_ = r
	apierror.JSON(w, http.StatusGone, map[string]any{
		"error": map[string]any{
			"code":    "ENDPOINT_DEPRECATED",
			"message": "Use POST /api/v1/routes/generate with mode and passenger_ids (RN-08.35)",
		},
	})
}

func (h *RouteHandler) approveRouteProposal(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	rid, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	rt, err := h.approveProposalUC.Execute(r.Context(), tenantID, rid)
	if err != nil {
		h.handleErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, routeDetailFromRouteOnly(rt))
}

func (h *RouteHandler) rejectRouteProposal(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	rid, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	if err := h.rejectProposalUC.Execute(r.Context(), tenantID, rid); err != nil {
		h.handleErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *RouteHandler) bulkApproveRouteProposals(w http.ResponseWriter, r *http.Request) {
	h.bulkProposals(w, r, true)
}

func (h *RouteHandler) bulkRejectRouteProposals(w http.ResponseWriter, r *http.Request) {
	h.bulkProposals(w, r, false)
}

func (h *RouteHandler) bulkProposals(w http.ResponseWriter, r *http.Request, approve bool) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	var body bulkRouteIDsBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	var ids []uuid.UUID
	for _, s := range body.RouteIDs {
		u, err := uuid.Parse(strings.TrimSpace(s))
		if err != nil {
			apierror.BadRequest(w, "invalid route_ids entry", nil)
			return
		}
		ids = append(ids, u)
	}
	out, err := h.bulkProposalsUC.Execute(r.Context(), application.BulkRouteProposalsInput{
		TenantID: tenantID,
		RouteIDs: ids,
		Approve:  approve,
	})
	if err != nil {
		h.handleErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"processed": out.Processed,
			"failed":    out.Failed,
		},
	})
}

func (h *RouteHandler) reorderRouteStops(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	rid, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	var body reorderStopsBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	var ids []uuid.UUID
	for _, s := range body.PickupPointIDs {
		u, err := uuid.Parse(strings.TrimSpace(s))
		if err != nil {
			apierror.BadRequest(w, "invalid pickup_point_ids entry", nil)
			return
		}
		ids = append(ids, u)
	}
	rt, err := h.reorderStopsUC.Execute(r.Context(), tenantID, rid, ids)
	if err != nil {
		h.handleErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, routeDetailFromRouteOnly(rt))
}

// routeDetailFromRouteOnly returns route fields without occupancy (same shape as core list for MVP).
func routeDetailFromRouteOnly(rt *domain.Route) map[string]any {
	m := routeCoreJSON(rt)
	m["vehicle_passenger_capacity"] = 0
	m["active_passenger_count"] = 0
	m["pickup_point_count"] = 0
	m["capacity_remaining"] = 0
	m["capacity_ok"] = true
	m["duration_ok"] = true
	m["is_operable"] = rt.Status == domain.RouteStatusPublished &&
		rt.OperationalStatus == domain.OperationalActive &&
		rt.ApprovalStatus == domain.ApprovalApproved
	m["has_active_contract"] = rt.OperationalStatus != domain.OperationalInactive
	return m
}
