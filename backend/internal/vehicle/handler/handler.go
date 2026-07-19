// Package handler exposes HTTP routes for the vehicle bounded context.
package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/platform/pagination"
	"github.com/FlavioVilaca/tracking/internal/vehicle/application"
	"github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

// VehicleHandler wires HTTP to vehicle use cases.
type VehicleHandler struct {
	createVehicleUC      *application.CreateVehicleUseCase
	getVehicleUC         *application.GetVehicleUseCase
	listVehiclesUC       *application.ListVehiclesUseCase
	updateVehicleUC      *application.UpdateVehicleUseCase
	patchVehicleStatusUC *application.PatchVehicleStatusUseCase
	timelineUC           *application.GetVehicleTimelineUseCase
	permCache            middleware.PermissionCache
}

// New constructs a VehicleHandler with all use cases and RBAC cache.
func New(
	repo domain.Repository,
	permCache middleware.PermissionCache,
) *VehicleHandler {
	return NewWithTimeline(repo, nil, permCache)
}

func NewWithTimeline(
	repo domain.Repository,
	timelineReader application.TimelineReader,
	permCache middleware.PermissionCache,
) *VehicleHandler {
	var timelineUC *application.GetVehicleTimelineUseCase
	if timelineReader != nil {
		timelineUC = application.NewGetVehicleTimelineUseCase(timelineReader)
	}
	return &VehicleHandler{
		createVehicleUC:      application.NewCreateVehicleUseCase(repo),
		getVehicleUC:         application.NewGetVehicleUseCase(repo),
		listVehiclesUC:       application.NewListVehiclesUseCase(repo),
		updateVehicleUC:      application.NewUpdateVehicleUseCase(repo),
		patchVehicleStatusUC: application.NewPatchVehicleStatusUseCase(repo),
		timelineUC:           timelineUC,
		permCache:            permCache,
	}
}

func (h *VehicleHandler) create(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())

	var req createVehicleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	carrierID, ok := parseOptionalUUID(w, req.CarrierID, "carrier_id")
	if !ok {
		return
	}

	out, err := h.createVehicleUC.Execute(r.Context(), application.CreateVehicleInput{
		TenantID:          tenantID,
		CarrierID:         carrierID,
		LicensePlate:      req.LicensePlate,
		InternalCode:      req.InternalCode,
		Brand:             req.Brand,
		Model:             req.Model,
		ManufactureYear:   req.ManufactureYear,
		PassengerCapacity: req.PassengerCapacity,
		VehicleCategory:   req.VehicleCategory,
		Notes:             req.Notes,
	})
	if err != nil {
		h.handleError(w, err)
		return
	}

	resp := toVehicleDetailResponse(out.Vehicle, 0)
	if len(out.Warnings) > 0 {
		resp["warnings"] = out.Warnings
	}
	apierror.JSONData(w, http.StatusCreated, resp)
}

func (h *VehicleHandler) list(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	p := pagination.ParseParams(r)

	var st *domain.VehicleStatus
	if s := strings.TrimSpace(r.URL.Query().Get("status")); s != "" {
		vs := domain.VehicleStatus(s)
		if !vs.Valid() {
			apierror.BadRequest(w, "invalid status filter", nil)
			return
		}
		st = &vs
	}

	out, err := h.listVehiclesUC.Execute(r.Context(), application.ListVehiclesInput{
		TenantID: tenantID,
		Status:   st,
		Search:   r.URL.Query().Get("q"),
		Page:     p.Page,
		Limit:    p.PerPage,
	})
	if err != nil {
		h.handleError(w, err)
		return
	}

	items := make([]vehicleListItemResponse, 0, len(out.Vehicles))
	for i := range out.Vehicles {
		items = append(items, toVehicleListItem(&out.Vehicles[i]))
	}
	apierror.JSON(w, http.StatusOK, pagination.NewResult(items, out.Total, p))
}

func (h *VehicleHandler) get(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	out, err := h.getVehicleUC.Execute(r.Context(), tenantID, id)
	if err != nil {
		h.handleError(w, err)
		return
	}

	apierror.JSONData(w, http.StatusOK, toVehicleDetailResponse(out.Vehicle, out.ActivePlannedRouteCount))
}

func (h *VehicleHandler) update(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	var req updateVehicleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	carrierID, ok := parseOptionalUUID(w, req.CarrierID, "carrier_id")
	if !ok {
		return
	}

	out, err := h.updateVehicleUC.Execute(r.Context(), application.UpdateVehicleInput{
		TenantID:          tenantID,
		ID:                id,
		CarrierID:         carrierID,
		LicensePlate:      req.LicensePlate,
		InternalCode:      req.InternalCode,
		Brand:             req.Brand,
		Model:             req.Model,
		ManufactureYear:   req.ManufactureYear,
		PassengerCapacity: req.PassengerCapacity,
		VehicleCategory:   req.VehicleCategory,
		Notes:             req.Notes,
	})
	if err != nil {
		h.handleError(w, err)
		return
	}

	resp := toVehicleDetailResponse(out.Vehicle, 0)
	if len(out.Warnings) > 0 {
		resp["warnings"] = out.Warnings
	}
	apierror.JSONData(w, http.StatusOK, resp)
}

func (h *VehicleHandler) patchStatus(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	var req patchVehicleStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}

	out, err := h.patchVehicleStatusUC.Execute(r.Context(), application.PatchVehicleStatusInput{
		TenantID:  tenantID,
		VehicleID: id,
		Status:    domain.VehicleStatus(req.Status),
	})
	if err != nil {
		h.handleError(w, err)
		return
	}

	resp := map[string]any{
		"vehicle":                    toVehicleDetailResponse(out.Vehicle, out.ActivePlannedRouteCount),
		"warnings":                   out.Warnings,
		"active_planned_route_count": out.ActivePlannedRouteCount,
	}
	apierror.JSONData(w, http.StatusOK, resp)
}

func (h *VehicleHandler) getTimeline(w http.ResponseWriter, r *http.Request) {
	if h.timelineUC == nil {
		apierror.NotFound(w, "timeline not available")
		return
	}
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	p := pagination.ParseParams(r)

	var from, to *time.Time
	if s := strings.TrimSpace(r.URL.Query().Get("from")); s != "" {
		tm, err := parseRFC3339OrDate(s)
		if err != nil {
			apierror.BadRequest(w, "from must be RFC3339 or YYYY-MM-DD", nil)
			return
		}
		from = &tm
	}
	if s := strings.TrimSpace(r.URL.Query().Get("to")); s != "" {
		tm, err := parseRFC3339OrDate(s)
		if err != nil {
			apierror.BadRequest(w, "to must be RFC3339 or YYYY-MM-DD", nil)
			return
		}
		to = &tm
	}
	var eventTypes []string
	if raw := strings.TrimSpace(r.URL.Query().Get("event_types")); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				eventTypes = append(eventTypes, part)
			}
		}
	}

	out, err := h.timelineUC.Execute(r.Context(), tenantID, id, application.TimelineFilter{
		From:       from,
		To:         to,
		EventTypes: eventTypes,
		Page:       p.Page,
		PerPage:    p.PerPage,
	})
	if err != nil {
		h.handleError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(out.Items))
	for _, it := range out.Items {
		m := map[string]any{
			"id":          it.ID,
			"event_type":  it.EventType,
			"occurred_at": it.OccurredAt.UTC().Format(time.RFC3339Nano),
			"title":       it.Title,
			"description": it.Description,
			"metadata":    it.Metadata,
		}
		if it.Amount != nil {
			m["amount"] = *it.Amount
		}
		if it.Km != nil {
			m["km"] = *it.Km
		}
		items = append(items, m)
	}
	pageResult := pagination.NewResult(items, int(out.Total), p)
	apierror.JSON(w, http.StatusOK, map[string]any{
		"data":       pageResult.Data,
		"pagination": pageResult.Pagination,
		"summary": map[string]any{
			"total_fuel":        out.Summary.TotalFuel,
			"total_maintenance": out.Summary.TotalMaintenance,
			"total_cost":        out.Summary.TotalCost,
			"total_km":          out.Summary.TotalKm,
			"cost_per_km":       out.Summary.CostPerKm,
		},
	})
}

func parseRFC3339OrDate(raw string) (time.Time, error) {
	if tm, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return tm.UTC(), nil
	}
	if tm, err := time.Parse(time.RFC3339, raw); err == nil {
		return tm.UTC(), nil
	}
	if tm, err := time.Parse("2006-01-02", raw); err == nil {
		return tm.UTC(), nil
	}
	return time.Time{}, errors.New("invalid date")
}

func parseUUID(w http.ResponseWriter, s string) (uuid.UUID, bool) {
	id, err := uuid.Parse(s)
	if err != nil {
		apierror.BadRequest(w, "invalid UUID in path", nil)
		return uuid.UUID{}, false
	}
	return id, true
}

func parseOptionalUUID(w http.ResponseWriter, raw, field string) (uuid.UUID, bool) {
	if strings.TrimSpace(raw) == "" {
		apierror.BadRequest(w, field+" is required", []apierror.FieldError{
			{Field: field, Rule: "required", Message: field + " is required"},
		})
		return uuid.UUID{}, false
	}
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		apierror.BadRequest(w, "invalid "+field, []apierror.FieldError{
			{Field: field, Rule: "invalid", Message: "invalid UUID"},
		})
		return uuid.UUID{}, false
	}
	return id, true
}

func (h *VehicleHandler) handleError(w http.ResponseWriter, err error) {
	var nfe *domain.VehicleNotFoundError
	if errors.As(err, &nfe) {
		apierror.NotFound(w, nfe.Error())
		return
	}
	var cnf *domain.CarrierNotFoundError
	if errors.As(err, &cnf) {
		apierror.NotFound(w, cnf.Error())
		return
	}
	var dup *domain.DuplicateLicensePlateError
	if errors.As(err, &dup) {
		apierror.ConflictWithCode(w, "DUPLICATE_LICENSE_PLATE", dup.Error())
		return
	}
	var ve *domain.ValidationError
	if errors.As(err, &ve) {
		apierror.BadRequest(w, ve.Error(), []apierror.FieldError{
			{Field: ve.Field, Rule: ve.Rule, Message: ve.Message},
		})
		return
	}
	apierror.Handle(w, err)
}
