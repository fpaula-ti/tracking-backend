// Package handler exposes HTTP routes for the driver bounded context.
package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/driver/application"
	"github.com/FlavioVilaca/tracking/internal/driver/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/platform/pagination"
)

// DriverHandler wires HTTP to driver use cases.
type DriverHandler struct {
	createDriverUC        *application.CreateDriverUseCase
	getDriverUC           *application.GetDriverUseCase
	listDriversUC         *application.ListDriversUseCase
	updateDriverUC        *application.UpdateDriverUseCase
	patchDriverStatusUC   *application.PatchDriverStatusUseCase
	resetDriverPasswordUC *application.ResetDriverPasswordUseCase
	regeneratePersonalUC  *application.RegeneratePersonalCodeUseCase
	permCache             middleware.PermissionCache
}

// New constructs a DriverHandler with all use cases and RBAC cache.
func New(
	createDriverUC *application.CreateDriverUseCase,
	getDriverUC *application.GetDriverUseCase,
	listDriversUC *application.ListDriversUseCase,
	updateDriverUC *application.UpdateDriverUseCase,
	patchDriverStatusUC *application.PatchDriverStatusUseCase,
	resetDriverPasswordUC *application.ResetDriverPasswordUseCase,
	regeneratePersonalUC *application.RegeneratePersonalCodeUseCase,
	permCache middleware.PermissionCache,
) *DriverHandler {
	return &DriverHandler{
		createDriverUC:        createDriverUC,
		getDriverUC:           getDriverUC,
		listDriversUC:         listDriversUC,
		updateDriverUC:        updateDriverUC,
		patchDriverStatusUC:   patchDriverStatusUC,
		resetDriverPasswordUC: resetDriverPasswordUC,
		regeneratePersonalUC:  regeneratePersonalUC,
		permCache:             permCache,
	}
}

type createDriverRequest struct {
	Name     string `json:"name"`
	Document string `json:"document"`
	Phone    string `json:"phone"`
	Email    string `json:"email"`
}

func (h *DriverHandler) create(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	var req createDriverRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	out, err := h.createDriverUC.Execute(r.Context(), application.CreateDriverInput{
		TenantID: tenantID,
		Name:     req.Name,
		Document: req.Document,
		Phone:    req.Phone,
		Email:    req.Email,
	})
	if err != nil {
		h.handleError(w, err)
		return
	}
	d, activeRoutes, err := h.getDriverUC.Execute(r.Context(), tenantID, out.Driver.ID)
	if err != nil {
		h.handleError(w, err)
		return
	}
	apierror.JSONData(w, http.StatusCreated, map[string]any{
		"driver":        toDriverResponse(d, activeRoutes),
		"personal_code": out.PersonalCode,
	})
}

func (h *DriverHandler) list(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	p := pagination.ParseParams(r)

	var st *domain.DriverStatus
	if s := strings.TrimSpace(r.URL.Query().Get("status")); s != "" {
		ds := domain.DriverStatus(s)
		if !ds.Valid() {
			apierror.BadRequest(w, "invalid status filter", nil)
			return
		}
		st = &ds
	}

	out, err := h.listDriversUC.Execute(r.Context(), tenantID, st, r.URL.Query().Get("q"), p.Page, p.PerPage)
	if err != nil {
		h.handleError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(out.Drivers))
	for i := range out.Drivers {
		_, ar, err := h.getDriverUC.Execute(r.Context(), tenantID, out.Drivers[i].ID)
		if err != nil {
			h.handleError(w, err)
			return
		}
		items = append(items, toDriverResponse(&out.Drivers[i], ar))
	}
	meta := pagination.Meta{
		Page:       p.Page,
		PerPage:    p.PerPage,
		Total:      out.Total,
		TotalPages: paginationTotalPages(out.Total, p.PerPage),
	}
	apierror.JSON(w, http.StatusOK, map[string]any{
		"data": items,
		"meta": meta,
	})
}

func paginationTotalPages(total, perPage int) int {
	if perPage <= 0 {
		return 1
	}
	tp := total / perPage
	if total%perPage != 0 {
		tp++
	}
	if tp == 0 {
		return 1
	}
	return tp
}

func (h *DriverHandler) get(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	d, activeRoutes, err := h.getDriverUC.Execute(r.Context(), tenantID, id)
	if err != nil {
		h.handleError(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, toDriverResponse(d, activeRoutes))
}

type updateDriverRequest struct {
	Name     string `json:"name"`
	Document string `json:"document"`
	Phone    string `json:"phone"`
	Email    string `json:"email"`
}

func (h *DriverHandler) update(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	var req updateDriverRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	out, err := h.updateDriverUC.Execute(r.Context(), application.UpdateDriverInput{
		TenantID: tenantID,
		ID:       id,
		Name:     req.Name,
		Document: req.Document,
		Phone:    req.Phone,
		Email:    req.Email,
	})
	if err != nil {
		h.handleError(w, err)
		return
	}
	d, activeRoutes, err := h.getDriverUC.Execute(r.Context(), tenantID, out.Driver.ID)
	if err != nil {
		h.handleError(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, toDriverResponse(d, activeRoutes))
}

type patchDriverStatusRequest struct {
	Status string `json:"status"`
}

func (h *DriverHandler) patchStatus(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	var req patchDriverStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	out, err := h.patchDriverStatusUC.Execute(r.Context(), tenantID, id, domain.DriverStatus(strings.TrimSpace(req.Status)))
	if err != nil {
		h.handleError(w, err)
		return
	}
	d, activeRoutes, err := h.getDriverUC.Execute(r.Context(), tenantID, out.Driver.ID)
	if err != nil {
		h.handleError(w, err)
		return
	}
	resp := toDriverResponse(d, activeRoutes)
	if len(out.Warnings) > 0 {
		resp["warnings"] = out.Warnings
	}
	apierror.JSONData(w, http.StatusOK, resp)
}

func (h *DriverHandler) resetPassword(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	pw, err := h.resetDriverPasswordUC.Execute(r.Context(), tenantID, id)
	if err != nil {
		h.handleError(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, map[string]any{"temp_password": pw})
}

func (h *DriverHandler) regenerateCode(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	code, err := h.regeneratePersonalUC.Execute(r.Context(), tenantID, id)
	if err != nil {
		h.handleError(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, map[string]any{"personal_code": code})
}

func parseUUID(w http.ResponseWriter, s string) (uuid.UUID, bool) {
	id, err := uuid.Parse(s)
	if err != nil {
		apierror.BadRequest(w, "invalid UUID in path", nil)
		return uuid.UUID{}, false
	}
	return id, true
}

func (h *DriverHandler) handleError(w http.ResponseWriter, err error) {
	var dnf *domain.DriverNotFoundError
	if errors.As(err, &dnf) {
		apierror.NotFound(w, dnf.Error())
		return
	}
	var dup *domain.DuplicateDriverDocumentError
	if errors.As(err, &dup) {
		apierror.ConflictWithCode(w, "DUPLICATE_DOCUMENT", dup.Error())
		return
	}
	var ist *domain.InvalidDriverStatusTransitionError
	if errors.As(err, &ist) {
		apierror.UnprocessableEntityWithCode(w, "INVALID_STATUS_TRANSITION", ist.Error(), nil)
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
