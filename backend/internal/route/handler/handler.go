// Package handler exposes HTTP routes for the route bounded context (module 08).
package handler

import (
	"encoding/json"
	"errors"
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

// RouteHandler wires HTTP to route use cases.
type RouteHandler struct {
	createUC          *application.CreateRouteUseCase
	getUC             *application.GetRouteUseCase
	listUC            *application.ListRoutesUseCase
	updateUC          *application.UpdateRouteUseCase
	patchUC           *application.PatchRouteUseCase
	calcGeomUC        *application.CalculateGeometryUseCase
	approveDurationUC *application.ApproveDurationOverrideUseCase
	publishUC         *application.PublishRouteUseCase

	generateRoutesUC    *application.GenerateRoutesUseCase
	assignPassengersUC  *application.AssignPassengersUseCase
	listExecUC          *application.ListRouteGenerationExecutionsUseCase
	getExecUC         *application.GetRouteGenerationExecutionUseCase
	regenerateUC      *application.RegenerateRouteGenerationUseCase
	approveProposalUC *application.ApproveRouteProposalUseCase
	rejectProposalUC  *application.RejectRouteProposalUseCase
	bulkProposalsUC   *application.BulkRouteProposalsUseCase
	reorderStopsUC    *application.ReorderRouteStopsUseCase

	permCache middleware.PermissionCache
}

// New constructs a RouteHandler.
func New(
	createUC *application.CreateRouteUseCase,
	getUC *application.GetRouteUseCase,
	listUC *application.ListRoutesUseCase,
	updateUC *application.UpdateRouteUseCase,
	patchUC *application.PatchRouteUseCase,
	calcGeomUC *application.CalculateGeometryUseCase,
	approveDurationUC *application.ApproveDurationOverrideUseCase,
	publishUC *application.PublishRouteUseCase,
	generateRoutesUC *application.GenerateRoutesUseCase,
	assignPassengersUC *application.AssignPassengersUseCase,
	listExecUC *application.ListRouteGenerationExecutionsUseCase,
	getExecUC *application.GetRouteGenerationExecutionUseCase,
	regenerateUC *application.RegenerateRouteGenerationUseCase,
	approveProposalUC *application.ApproveRouteProposalUseCase,
	rejectProposalUC *application.RejectRouteProposalUseCase,
	bulkProposalsUC *application.BulkRouteProposalsUseCase,
	reorderStopsUC *application.ReorderRouteStopsUseCase,
	permCache middleware.PermissionCache,
) *RouteHandler {
	return &RouteHandler{
		createUC:          createUC,
		getUC:             getUC,
		listUC:            listUC,
		updateUC:          updateUC,
		patchUC:           patchUC,
		calcGeomUC:        calcGeomUC,
		approveDurationUC: approveDurationUC,
		publishUC:         publishUC,

		generateRoutesUC:   generateRoutesUC,
		assignPassengersUC: assignPassengersUC,
		listExecUC:         listExecUC,
		getExecUC:         getExecUC,
		regenerateUC:      regenerateUC,
		approveProposalUC: approveProposalUC,
		rejectProposalUC:  rejectProposalUC,
		bulkProposalsUC:   bulkProposalsUC,
		reorderStopsUC:    reorderStopsUC,

		permCache: permCache,
	}
}

type routeCreateBody struct {
	Name              string   `json:"name"`
	Code              string   `json:"code"`
	CarrierID         string   `json:"carrier_id"`
	VehicleID         string   `json:"vehicle_id"`
	DriverID          string   `json:"driver_id"`
	ArrivalDeadline   string   `json:"arrival_deadline"`
	UnitCost          *float64 `json:"unit_cost"`
	InternalCode      *string  `json:"internal_code"`
	OperationalStatus *string  `json:"operational_status"`
}

func (h *RouteHandler) create(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	var body routeCreateBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	if body.InternalCode != nil {
		writeRouteErr(w, http.StatusUnprocessableEntity, "INTERNAL_CODE_IMMUTABLE", "internal_code cannot be set via this API")
		return
	}
	if body.OperationalStatus != nil {
		writeRouteErr(w, http.StatusUnprocessableEntity, "OPERATIONAL_STATUS_READONLY", "operational_status cannot be changed via this API")
		return
	}
	vid, err := uuid.Parse(strings.TrimSpace(body.VehicleID))
	if err != nil {
		apierror.BadRequest(w, "invalid vehicle_id", nil)
		return
	}
	cid, err := uuid.Parse(strings.TrimSpace(body.CarrierID))
	if err != nil {
		apierror.BadRequest(w, "invalid carrier_id", nil)
		return
	}
	did, err := uuid.Parse(strings.TrimSpace(body.DriverID))
	if err != nil {
		apierror.BadRequest(w, "invalid driver_id", nil)
		return
	}
	rt, err := h.createUC.Execute(r.Context(), application.CreateRouteInput{
		TenantID:        tenantID,
		Name:            body.Name,
		Code:            body.Code,
		CarrierID:       cid,
		VehicleID:       vid,
		DriverID:        did,
		ArrivalDeadline: body.ArrivalDeadline,
		UnitCost:        body.UnitCost,
	})
	if err != nil {
		h.handleErr(w, err)
		return
	}
	detail, err := h.getUC.Execute(r.Context(), tenantID, rt.ID)
	if err != nil {
		h.handleErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusCreated, routeDetailJSON(detail))
}

func (h *RouteHandler) get(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	detail, err := h.getUC.Execute(r.Context(), tenantID, id)
	if err != nil {
		h.handleErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, routeDetailJSON(detail))
}

func (h *RouteHandler) list(w http.ResponseWriter, r *http.Request) {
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
	var status *domain.RouteStatus
	if s := strings.TrimSpace(q.Get("status")); s != "" {
		st := domain.RouteStatus(s)
		if !st.Valid() {
			apierror.BadRequest(w, "invalid status filter; allowed: draft, published, archived", nil)
			return
		}
		status = &st
	}
	var vehicleID, driverID, carrierID *uuid.UUID
	if s := strings.TrimSpace(q.Get("vehicle_id")); s != "" {
		u, err := uuid.Parse(s)
		if err != nil {
			apierror.BadRequest(w, "invalid vehicle_id", nil)
			return
		}
		vehicleID = &u
	}
	if s := strings.TrimSpace(q.Get("driver_id")); s != "" {
		u, err := uuid.Parse(s)
		if err != nil {
			apierror.BadRequest(w, "invalid driver_id", nil)
			return
		}
		driverID = &u
	}
	if s := strings.TrimSpace(q.Get("carrier_id")); s != "" {
		u, err := uuid.Parse(s)
		if err != nil {
			apierror.BadRequest(w, "invalid carrier_id", nil)
			return
		}
		carrierID = &u
	}
	var opStatus *domain.OperationalStatus
	if s := strings.TrimSpace(q.Get("operational_status")); s != "" {
		st := domain.OperationalStatus(s)
		if !st.Valid() {
			apierror.BadRequest(w, "invalid operational_status filter; allowed: active, inactive_pending, inactive", nil)
			return
		}
		opStatus = &st
	}
	var appr *domain.ApprovalStatus
	if s := strings.TrimSpace(q.Get("approval_status")); s != "" {
		st := domain.ApprovalStatus(s)
		if !st.Valid() {
			apierror.BadRequest(w, "invalid approval_status filter; allowed: approved, awaiting_approval", nil)
			return
		}
		appr = &st
	}
	out, err := h.listUC.Execute(r.Context(), application.ListRoutesInput{
		TenantID:          tenantID,
		CarrierID:         carrierID,
		Status:            status,
		OperationalStatus: opStatus,
		ApprovalStatus:    appr,
		VehicleID:         vehicleID,
		DriverID:          driverID,
		Search:            strings.TrimSpace(q.Get("q")),
		Page:              page,
		Limit:             perPage,
	})
	if err != nil {
		h.handleErr(w, err)
		return
	}
	items := make([]map[string]any, 0, len(out.Routes))
	for i := range out.Routes {
		rt := &out.Routes[i]
		items = append(items, routeListSummaryJSON(rt, out.PassengerCounts[rt.ID]))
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

func (h *RouteHandler) replace(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	var body routeCreateBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	if body.InternalCode != nil {
		writeRouteErr(w, http.StatusUnprocessableEntity, "INTERNAL_CODE_IMMUTABLE", "internal_code cannot be set via this API")
		return
	}
	if body.OperationalStatus != nil {
		writeRouteErr(w, http.StatusUnprocessableEntity, "OPERATIONAL_STATUS_READONLY", "operational_status cannot be changed via this API")
		return
	}
	vid, err := uuid.Parse(strings.TrimSpace(body.VehicleID))
	if err != nil {
		apierror.BadRequest(w, "invalid vehicle_id", nil)
		return
	}
	cid, err := uuid.Parse(strings.TrimSpace(body.CarrierID))
	if err != nil {
		apierror.BadRequest(w, "invalid carrier_id", nil)
		return
	}
	did, err := uuid.Parse(strings.TrimSpace(body.DriverID))
	if err != nil {
		apierror.BadRequest(w, "invalid driver_id", nil)
		return
	}
	_, err = h.updateUC.Execute(r.Context(), application.UpdateRouteInput{
		TenantID:        tenantID,
		ID:              id,
		Name:            body.Name,
		Code:            body.Code,
		CarrierID:       cid,
		VehicleID:       vid,
		DriverID:        did,
		ArrivalDeadline: body.ArrivalDeadline,
		UnitCost:        body.UnitCost,
	})
	if err != nil {
		h.handleErr(w, err)
		return
	}
	detail, err := h.getUC.Execute(r.Context(), tenantID, id)
	if err != nil {
		h.handleErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, routeDetailJSON(detail))
}

type routePatchBody struct {
	Name              *string  `json:"name"`
	Code              *string  `json:"code"`
	CarrierID         *string  `json:"carrier_id"`
	VehicleID         *string  `json:"vehicle_id"`
	DriverID          *string  `json:"driver_id"`
	ArrivalDeadline   *string  `json:"arrival_deadline"`
	UnitCost          *float64 `json:"unit_cost"`
	Status            *string  `json:"status"`
	InternalCode      *string  `json:"internal_code"`
	OperationalStatus *string  `json:"operational_status"`
}

func (h *RouteHandler) patch(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	var body routePatchBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	if body.InternalCode != nil {
		writeRouteErr(w, http.StatusUnprocessableEntity, "INTERNAL_CODE_IMMUTABLE", "internal_code cannot be set via this API")
		return
	}
	if body.OperationalStatus != nil {
		writeRouteErr(w, http.StatusUnprocessableEntity, "OPERATIONAL_STATUS_READONLY", "operational_status cannot be changed via this API")
		return
	}
	in := application.PatchRouteInput{TenantID: tenantID, ID: id}
	if body.Name != nil {
		in.Name = body.Name
	}
	if body.Code != nil {
		in.Code = body.Code
	}
	if body.CarrierID != nil {
		u, err := uuid.Parse(strings.TrimSpace(*body.CarrierID))
		if err != nil {
			apierror.BadRequest(w, "invalid carrier_id", nil)
			return
		}
		in.CarrierID = &u
	}
	if body.VehicleID != nil {
		u, err := uuid.Parse(strings.TrimSpace(*body.VehicleID))
		if err != nil {
			apierror.BadRequest(w, "invalid vehicle_id", nil)
			return
		}
		in.VehicleID = &u
	}
	if body.DriverID != nil {
		u, err := uuid.Parse(strings.TrimSpace(*body.DriverID))
		if err != nil {
			apierror.BadRequest(w, "invalid driver_id", nil)
			return
		}
		in.DriverID = &u
	}
	if body.ArrivalDeadline != nil {
		in.ArrivalDeadline = body.ArrivalDeadline
	}
	if body.UnitCost != nil {
		in.UnitCost = body.UnitCost
	}
	if body.Status != nil {
		st := domain.RouteStatus(strings.TrimSpace(*body.Status))
		if !st.Valid() {
			apierror.BadRequest(w, "invalid status", nil)
			return
		}
		in.Status = &st
	}
	detail, err := h.patchUC.Execute(r.Context(), in)
	if err != nil {
		h.handleErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, routeDetailJSON(detail))
}

func (h *RouteHandler) calculateGeometry(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	detail, err := h.calcGeomUC.Execute(r.Context(), tenantID, id)
	if err != nil {
		h.handleErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, routeDetailJSON(detail))
}

func (h *RouteHandler) approveDurationOverride(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	detail, err := h.approveDurationUC.Execute(r.Context(), tenantID, id, userID)
	if err != nil {
		h.handleErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, routeDetailJSON(detail))
}

func (h *RouteHandler) publish(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	out, err := h.publishUC.Execute(r.Context(), tenantID, id)
	if err != nil {
		h.handleErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, routeDetailJSON(out.Detail))
}

func parseUUID(w http.ResponseWriter, s string) (uuid.UUID, bool) {
	id, err := uuid.Parse(s)
	if err != nil {
		apierror.BadRequest(w, "invalid UUID in path", nil)
		return uuid.UUID{}, false
	}
	return id, true
}

func routeDetailJSON(d application.RouteDetail) map[string]any {
	rt := d.Route
	m := routeCoreJSON(&rt)
	m["vehicle_passenger_capacity"] = d.VehiclePassengerCapacity
	m["active_passenger_count"] = d.ActivePassengerCount
	m["pickup_point_count"] = d.PickupPointCount
	m["capacity_remaining"] = d.CapacityRemaining
	m["capacity_ok"] = d.CapacityOK
	m["duration_ok"] = d.DurationOK
	m["is_operable"] = d.IsOperable
	m["has_active_contract"] = d.HasActiveContract
	if len(d.Warnings) > 0 {
		m["warnings"] = d.Warnings
	}
	if rt.Status == domain.RouteStatusArchived {
		m["affected_passengers_count"] = d.AffectedPassengersCount
	}
	if d.RoutingEngine != nil {
		m["routing_engine"] = *d.RoutingEngine
	}
	return m
}

// routeListSummaryJSON is the paginated list payload — omits heavy geometry/snapshot fields.
func routeListSummaryJSON(rt *domain.Route, activePassengerCount int) map[string]any {
	m := map[string]any{
		"id":                            rt.ID.String(),
		"tenant_id":                     rt.TenantID.String(),
		"carrier_id":                    rt.CarrierID.String(),
		"vehicle_id":                    rt.VehicleID.String(),
		"driver_id":                     rt.DriverID.String(),
		"internal_code":                 rt.InternalCode,
		"code":                          rt.Code,
		"name":                          rt.Name,
		"arrival_deadline":              rt.ArrivalDeadline,
		"status":                        string(rt.Status),
		"approval_status":               string(rt.ApprovalStatus),
		"operational_status":            string(rt.OperationalStatus),
		"operational_status_changed_at": rt.OperationalStatusChangedAt.UTC().Format(timeRFC3339Nano),
		"published_version":             rt.PublishedVersion,
		"duration_override_approved":    rt.DurationOverrideApproved,
		"created_at":                    rt.CreatedAt.UTC().Format(timeRFC3339Nano),
		"updated_at":                    rt.UpdatedAt.UTC().Format(timeRFC3339Nano),
		"vehicle_passenger_capacity":    0,
		"active_passenger_count":        activePassengerCount,
		"pickup_point_count":            0,
		"capacity_remaining":            0,
		"capacity_ok":                   true,
		"duration_ok":                   true,
		"is_operable": rt.Status == domain.RouteStatusPublished &&
			rt.OperationalStatus == domain.OperationalActive &&
			rt.ApprovalStatus == domain.ApprovalApproved,
		"has_active_contract": rt.OperationalStatus != domain.OperationalInactive,
	}
	if rt.UnitCost != nil {
		m["unit_cost"] = *rt.UnitCost
	} else {
		m["unit_cost"] = nil
	}
	if rt.EstimatedDistanceKm != nil {
		m["estimated_distance_km"] = *rt.EstimatedDistanceKm
	} else {
		m["estimated_distance_km"] = nil
	}
	if rt.EstimatedTravelDurationMin != nil {
		m["estimated_travel_duration_min"] = *rt.EstimatedTravelDurationMin
	} else {
		m["estimated_travel_duration_min"] = nil
	}
	if rt.GeometryCalculatedAt != nil {
		m["geometry_calculated_at"] = rt.GeometryCalculatedAt.UTC().Format(timeRFC3339Nano)
	} else {
		m["geometry_calculated_at"] = nil
	}
	if rt.LastPublishedAt != nil {
		m["last_published_at"] = rt.LastPublishedAt.UTC().Format(timeRFC3339Nano)
	} else {
		m["last_published_at"] = nil
	}
	if rt.DurationOverrideApprovedBy != nil {
		m["duration_override_approved_by"] = rt.DurationOverrideApprovedBy.String()
	} else {
		m["duration_override_approved_by"] = nil
	}
	if rt.DurationOverrideApprovedAt != nil {
		m["duration_override_approved_at"] = rt.DurationOverrideApprovedAt.UTC().Format(timeRFC3339Nano)
	} else {
		m["duration_override_approved_at"] = nil
	}
	return m
}

func routeCoreJSON(rt *domain.Route) map[string]any {
	m := map[string]any{
		"id":                            rt.ID.String(),
		"tenant_id":                     rt.TenantID.String(),
		"carrier_id":                    rt.CarrierID.String(),
		"vehicle_id":                    rt.VehicleID.String(),
		"driver_id":                     rt.DriverID.String(),
		"internal_code":                 rt.InternalCode,
		"code":                          rt.Code,
		"name":                          rt.Name,
		"arrival_deadline":              rt.ArrivalDeadline,
		"status":                        string(rt.Status),
		"approval_status":               string(rt.ApprovalStatus),
		"operational_status":            string(rt.OperationalStatus),
		"operational_status_changed_at": rt.OperationalStatusChangedAt.UTC().Format(timeRFC3339Nano),
		"published_version":             rt.PublishedVersion,
		"duration_override_approved":    rt.DurationOverrideApproved,
		"created_at":                    rt.CreatedAt.UTC().Format(timeRFC3339Nano),
		"updated_at":                    rt.UpdatedAt.UTC().Format(timeRFC3339Nano),
	}
	if rt.UnitCost != nil {
		m["unit_cost"] = *rt.UnitCost
	} else {
		m["unit_cost"] = nil
	}
	if rt.EncodedPolyline != nil {
		m["encoded_polyline"] = *rt.EncodedPolyline
	} else {
		m["encoded_polyline"] = nil
	}
	if rt.EstimatedDistanceKm != nil {
		m["estimated_distance_km"] = *rt.EstimatedDistanceKm
	} else {
		m["estimated_distance_km"] = nil
	}
	if rt.EstimatedTravelDurationMin != nil {
		m["estimated_travel_duration_min"] = *rt.EstimatedTravelDurationMin
	} else {
		m["estimated_travel_duration_min"] = nil
	}
	if rt.GeometryCalculatedAt != nil {
		m["geometry_calculated_at"] = rt.GeometryCalculatedAt.UTC().Format(timeRFC3339Nano)
	} else {
		m["geometry_calculated_at"] = nil
	}
	if rt.LastPublishedAt != nil {
		m["last_published_at"] = rt.LastPublishedAt.UTC().Format(timeRFC3339Nano)
	} else {
		m["last_published_at"] = nil
	}
	if len(rt.ParametersSnapshot) > 0 {
		m["parameters_snapshot"] = json.RawMessage(rt.ParametersSnapshot)
	}
	if rt.DurationOverrideApprovedBy != nil {
		m["duration_override_approved_by"] = rt.DurationOverrideApprovedBy.String()
	} else {
		m["duration_override_approved_by"] = nil
	}
	if rt.DurationOverrideApprovedAt != nil {
		m["duration_override_approved_at"] = rt.DurationOverrideApprovedAt.UTC().Format(timeRFC3339Nano)
	} else {
		m["duration_override_approved_at"] = nil
	}
	return m
}

const timeRFC3339Nano = "2006-01-02T15:04:05.999999999Z07:00"

func (h *RouteHandler) handleErr(w http.ResponseWriter, err error) {
	var nfe *domain.RouteNotFoundError
	if errors.As(err, &nfe) {
		apierror.NotFound(w, nfe.Error())
		return
	}
	var dup *domain.DuplicateRouteCodeError
	if errors.As(err, &dup) {
		apierror.ConflictWithCode(w, "DUPLICATE_ROUTE_CODE", dup.Error())
		return
	}
	var rcr *domain.RouteCodeRequiredError
	if errors.As(err, &rcr) {
		apierror.BadRequestWithCode(w, "ROUTE_CODE_REQUIRED", rcr.Error(), nil)
		return
	}
	var imm *domain.InternalCodeImmutableError
	if errors.As(err, &imm) {
		writeRouteErr(w, http.StatusUnprocessableEntity, "INTERNAL_CODE_IMMUTABLE", imm.Error())
		return
	}
	var osr *domain.OperationalStatusReadonlyError
	if errors.As(err, &osr) {
		writeRouteErr(w, http.StatusUnprocessableEntity, "OPERATIONAL_STATUS_READONLY", osr.Error())
		return
	}
	var iot *domain.InvalidOperationalTransitionError
	if errors.As(err, &iot) {
		writeRouteErr(w, http.StatusUnprocessableEntity, "INVALID_OPERATIONAL_TRANSITION", iot.Error())
		return
	}
	var ve *domain.ValidationError
	if errors.As(err, &ve) {
		apierror.BadRequest(w, ve.Message, []apierror.FieldError{
			{Field: ve.Field, Rule: ve.Rule, Message: ve.Message},
		})
		return
	}
	var vu *domain.VehicleUnavailableError
	if errors.As(err, &vu) {
		writeRouteErr(w, http.StatusUnprocessableEntity, "VEHICLE_UNAVAILABLE", vu.Error())
		return
	}
	var di *domain.DriverInactiveError
	if errors.As(err, &di) {
		writeRouteErr(w, http.StatusUnprocessableEntity, "DRIVER_INACTIVE", di.Error())
		return
	}
	var ci *domain.TenantSuspendedError
	if errors.As(err, &ci) {
		writeRouteErr(w, http.StatusUnprocessableEntity, "TENANT_SUSPENDED", ci.Error())
		return
	}
	var cia *domain.CarrierInactiveError
	if errors.As(err, &cia) {
		writeRouteErr(w, http.StatusUnprocessableEntity, "CARRIER_INACTIVE", cia.Error())
		return
	}
	var cnf *domain.CarrierNotFoundError
	if errors.As(err, &cnf) {
		apierror.NotFound(w, cnf.Error())
		return
	}
	var vcm *domain.VehicleCarrierMismatchError
	if errors.As(err, &vcm) {
		writeRouteErr(w, http.StatusUnprocessableEntity, "VEHICLE_CARRIER_MISMATCH", vcm.Error())
		return
	}
	var ct *domain.CrossTenantReferenceError
	if errors.As(err, &ct) {
		writeRouteErr(w, http.StatusUnprocessableEntity, "CROSS_TENANT_REFERENCE", ct.Error())
		return
	}
	var cap *domain.CapacityExceededError
	if errors.As(err, &cap) {
		writeRouteErr(w, http.StatusUnprocessableEntity, "CAPACITY_EXCEEDED", cap.Error())
		return
	}
	var dur *domain.DurationExceedsLimitError
	if errors.As(err, &dur) {
		writeRouteErr(w, http.StatusUnprocessableEntity, "DURATION_EXCEEDS_LIMIT", dur.Error())
		return
	}
	var ng *domain.NoGeometryError
	if errors.As(err, &ng) {
		writeRouteErr(w, http.StatusUnprocessableEntity, "NO_GEOMETRY", ng.Error())
		return
	}
	var nop *domain.NoActivePickupPointsError
	if errors.As(err, &nop) {
		apierror.BadRequest(w, nop.Error(), nil)
		return
	}
	var dnn *domain.DurationOverrideNotNeededError
	if errors.As(err, &dnn) {
		apierror.BadRequest(w, dnn.Error(), nil)
		return
	}
	var rim *domain.RouteImmutableError
	if errors.As(err, &rim) {
		writeRouteErr(w, http.StatusConflict, "ROUTE_IMMUTABLE", rim.Error())
		return
	}
	var st *domain.StatusTransitionNotAllowedError
	if errors.As(err, &st) {
		apierror.BadRequest(w, st.Error(), nil)
		return
	}
	var ae *domain.ActiveExecutionsBlockArchiveError
	if errors.As(err, &ae) {
		writeRouteErr(w, http.StatusConflict, "ACTIVE_EXECUTIONS", ae.Error())
		return
	}
	var rno *domain.RouteNotOperableError
	if errors.As(err, &rno) {
		writeRouteErr(w, http.StatusUnprocessableEntity, "ROUTE_NOT_OPERABLE", rno.Error())
		return
	}
	var bag *domain.BagEmptyError
	if errors.As(err, &bag) {
		writeRouteErr(w, http.StatusUnprocessableEntity, "BAG_EMPTY", bag.Error())
		return
	}
	var nps *domain.NoPassengersSelectedError
	if errors.As(err, &nps) {
		apierror.BadRequestWithCode(w, "NO_PASSENGERS_SELECTED", nps.Error(), nil)
		return
	}
	var ngp *domain.NoGeocodedPassengersError
	if errors.As(err, &ngp) {
		writeRouteErr(w, http.StatusUnprocessableEntity, "NO_GEOCODED_PASSENGERS", ngp.Error())
		return
	}
	var ru *domain.RoutingUnavailableError
	if errors.As(err, &ru) {
		apierror.ServiceUnavailableWithCode(w, "ROUTING_UNAVAILABLE", ru.Error())
		return
	}
	var cdf *domain.CreateDisabledContractFullError
	if errors.As(err, &cdf) {
		writeRouteErr(w, http.StatusUnprocessableEntity, "CREATE_DISABLED_CONTRACT_FULL", cdf.Error())
		return
	}
	var rnr *domain.RedistributeNoRoutesError
	if errors.As(err, &rnr) {
		writeRouteErr(w, http.StatusUnprocessableEntity, "REDISTRIBUTE_NO_ROUTES", rnr.Error())
		return
	}
	var cec *domain.CapacityExceededClosedContractError
	if errors.As(err, &cec) {
		writeRouteErr(w, http.StatusUnprocessableEntity, "CAPACITY_EXCEEDED_CLOSED_CONTRACT", cec.Error())
		return
	}
	var vna *domain.VehicleTypeNotAllowedError
	if errors.As(err, &vna) {
		writeRouteErr(w, http.StatusUnprocessableEntity, "VEHICLE_TYPE_NOT_ALLOWED", vna.Error())
		return
	}
	var ntr *domain.NoTemplateRouteError
	if errors.As(err, &ntr) {
		apierror.BadRequest(w, ntr.Error(), nil)
		return
	}
	var genNf *domain.RouteGenerationExecutionNotFoundError
	if errors.As(err, &genNf) {
		apierror.NotFound(w, genNf.Error())
		return
	}
	var rps *domain.RouteProposalStateError
	if errors.As(err, &rps) {
		writeRouteErr(w, http.StatusConflict, "ROUTE_PROPOSAL_STATE", rps.Error())
		return
	}
	var re *domain.RoutingEngineUnavailableError
	if errors.As(err, &re) {
		apierror.ServiceUnavailableWithCode(w, "ROUTING_ENGINE_UNAVAILABLE", re.Error())
		return
	}
	var pu *domain.PickupPointsUnavailableError
	if errors.As(err, &pu) {
		apierror.ServiceUnavailableWithCode(w, "PICKUP_POINTS_UNAVAILABLE", pu.Error())
		return
	}
	apierror.Handle(w, err)
}

func writeRouteErr(w http.ResponseWriter, status int, code, message string) {
	switch status {
	case http.StatusConflict:
		apierror.ConflictWithCode(w, code, message)
	case http.StatusBadRequest:
		apierror.BadRequestWithCode(w, code, message, nil)
	default:
		apierror.UnprocessableEntityWithCode(w, code, message, nil)
	}
}
