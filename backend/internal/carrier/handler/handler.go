// Package handler exposes HTTP routes for the carrier bounded context.
package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/carrier/application"
	"github.com/FlavioVilaca/tracking/internal/carrier/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/platform/pagination"
)

// CarrierHandler wires HTTP to carrier use cases.
type CarrierHandler struct {
	createCarrierUC      *application.CreateCarrierUseCase
	getCarrierUC         *application.GetCarrierUseCase
	listCarriersUC       *application.ListCarriersUseCase
	updateCarrierUC      *application.UpdateCarrierUseCase
	patchCarrierStatusUC *application.PatchCarrierStatusUseCase
	permCache            middleware.PermissionCache
}

// New constructs a CarrierHandler with all use cases and RBAC cache.
func New(repo domain.Repository, permCache middleware.PermissionCache) *CarrierHandler {
	return &CarrierHandler{
		createCarrierUC:      application.NewCreateCarrierUseCase(repo),
		getCarrierUC:         application.NewGetCarrierUseCase(repo),
		listCarriersUC:       application.NewListCarriersUseCase(repo),
		updateCarrierUC:      application.NewUpdateCarrierUseCase(repo),
		patchCarrierStatusUC: application.NewPatchCarrierStatusUseCase(repo),
		permCache:            permCache,
	}
}

func (h *CarrierHandler) create(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	var req createCarrierRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}

	out, err := h.createCarrierUC.Execute(r.Context(), application.CreateCarrierInput{
		TenantID:            tenantID,
		Name:                req.Name,
		LegalName:           req.LegalName,
		Document:            req.Document,
		ContactName:         req.ContactName,
		Phone:               req.Phone,
		Email:               req.Email,
		ContractedVehicles:  req.ContractedVehicles,
		SeatsPerVehicle:     req.SeatsPerVehicle,
		ContractRoutesCount: req.ContractRoutesCount,
		ContractClosedValue: contractValueString(req.ContractClosedValue),
		Currency:            req.Currency,
		Notes:               req.Notes,
		BaseAddress:         req.BaseAddress,
		BaseLat:             req.BaseLat,
		BaseLng:             req.BaseLng,
	})
	if err != nil {
		h.handleError(w, err)
		return
	}
	apierror.JSONData(w, http.StatusCreated, toCarrierResponse(out.Carrier))
}

func (h *CarrierHandler) list(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	p := pagination.ParseParams(r)

	var st *domain.CarrierStatus
	if s := strings.TrimSpace(r.URL.Query().Get("status")); s != "" {
		cs := domain.CarrierStatus(s)
		if !cs.Valid() {
			apierror.BadRequest(w, "invalid status filter", nil)
			return
		}
		st = &cs
	}

	out, err := h.listCarriersUC.Execute(r.Context(), application.ListCarriersInput{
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

	items := make([]map[string]any, 0, len(out.Carriers))
	for i := range out.Carriers {
		items = append(items, toCarrierResponse(&out.Carriers[i]))
	}
	apierror.JSON(w, http.StatusOK, pagination.NewResult(items, out.Total, p))
}

func (h *CarrierHandler) get(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	c, err := h.getCarrierUC.Execute(r.Context(), tenantID, id)
	if err != nil {
		h.handleError(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, toCarrierResponse(c))
}

func (h *CarrierHandler) update(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	var req updateCarrierRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}

	out, err := h.updateCarrierUC.Execute(r.Context(), application.UpdateCarrierInput{
		TenantID:            tenantID,
		ID:                  id,
		Name:                req.Name,
		LegalName:           req.LegalName,
		Document:            req.Document,
		ContactName:         req.ContactName,
		Phone:               req.Phone,
		Email:               req.Email,
		ContractedVehicles:  req.ContractedVehicles,
		SeatsPerVehicle:     req.SeatsPerVehicle,
		ContractRoutesCount: req.ContractRoutesCount,
		ContractClosedValue: contractValueString(req.ContractClosedValue),
		Currency:            req.Currency,
		Notes:               req.Notes,
		BaseAddress:         req.BaseAddress,
		BaseLat:             req.BaseLat,
		BaseLng:             req.BaseLng,
	})
	if err != nil {
		h.handleError(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, toCarrierResponse(out.Carrier))
}

func (h *CarrierHandler) patchStatus(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	var req patchCarrierStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	out, err := h.patchCarrierStatusUC.Execute(r.Context(), tenantID, id, domain.CarrierStatus(strings.TrimSpace(req.Status)))
	if err != nil {
		h.handleError(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, toCarrierResponse(out.Carrier))
}

func contractValueString(n json.Number) string {
	return strings.TrimSpace(n.String())
}

func parseUUID(w http.ResponseWriter, s string) (uuid.UUID, bool) {
	id, err := uuid.Parse(s)
	if err != nil {
		apierror.BadRequest(w, "invalid UUID in path", nil)
		return uuid.UUID{}, false
	}
	return id, true
}

func (h *CarrierHandler) handleError(w http.ResponseWriter, err error) {
	var cnf *domain.CarrierNotFoundError
	if errors.As(err, &cnf) {
		apierror.NotFound(w, cnf.Error())
		return
	}
	var dup *domain.DuplicateCarrierDocumentError
	if errors.As(err, &dup) {
		apierror.ConflictWithCode(w, "DUPLICATE_DOCUMENT", dup.Error())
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
