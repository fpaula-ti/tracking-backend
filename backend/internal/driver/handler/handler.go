// Package handler exposes HTTP routes for the driver bounded context.
package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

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
	createMonthlyCostUC   *application.CreateMonthlyCostUseCase
	listMonthlyCostsUC    *application.ListMonthlyCostsUseCase
	getMonthlyCostUC      *application.GetMonthlyCostUseCase
	correctMonthlyCostUC  *application.CorrectMonthlyCostUseCase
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
	createMonthlyCostUC *application.CreateMonthlyCostUseCase,
	listMonthlyCostsUC *application.ListMonthlyCostsUseCase,
	getMonthlyCostUC *application.GetMonthlyCostUseCase,
	correctMonthlyCostUC *application.CorrectMonthlyCostUseCase,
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
		createMonthlyCostUC:   createMonthlyCostUC,
		listMonthlyCostsUC:    listMonthlyCostsUC,
		getMonthlyCostUC:      getMonthlyCostUC,
		correctMonthlyCostUC:  correctMonthlyCostUC,
		permCache:             permCache,
	}
}

type createDriverRequest struct {
	Name                string   `json:"name"`
	Document            *string  `json:"document"`
	CNHNumber           *string  `json:"cnh_number"`
	CNHExpiry           *string  `json:"cnh_expiry"`
	Email               *string  `json:"email"`
	Phone               *string  `json:"phone"`
	AddressStreet       *string  `json:"address_street"`
	AddressNumber       *string  `json:"address_number"`
	AddressNeighborhood *string  `json:"address_neighborhood"`
	AddressCity         *string  `json:"address_city"`
	AddressState        *string  `json:"address_state"`
	BaseLat             *float64 `json:"base_lat"`
	BaseLng             *float64 `json:"base_lng"`
	Notes               *string  `json:"notes"`
}

func (h *DriverHandler) create(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	var req createDriverRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	var cnhExpiry *time.Time
	if req.CNHExpiry != nil && strings.TrimSpace(*req.CNHExpiry) != "" {
		t, err := time.Parse("2006-01-02", strings.TrimSpace(*req.CNHExpiry))
		if err != nil {
			apierror.BadRequest(w, "cnh_expiry must be YYYY-MM-DD", nil)
			return
		}
		cnhExpiry = &t
	}
	out, err := h.createDriverUC.Execute(r.Context(), application.CreateDriverInput{
		TenantID:            tenantID,
		Name:                req.Name,
		Document:            req.Document,
		CNHNumber:           req.CNHNumber,
		CNHExpiry:           cnhExpiry,
		Email:               req.Email,
		Phone:               req.Phone,
		AddressStreet:       req.AddressStreet,
		AddressNumber:       req.AddressNumber,
		AddressNeighborhood: req.AddressNeighborhood,
		AddressCity:         req.AddressCity,
		AddressState:        req.AddressState,
		BaseLat:             req.BaseLat,
		BaseLng:             req.BaseLng,
		Notes:               req.Notes,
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
	today := time.Now().UTC().Truncate(24 * time.Hour)
	apierror.JSONData(w, http.StatusCreated, map[string]any{
		"driver":        toDriverResponse(d, activeRoutes, today),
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

	var cnhAlert *domain.CNHAlertFilter
	if ca := strings.TrimSpace(r.URL.Query().Get("cnh_alert")); ca != "" {
		f := domain.CNHAlertFilter(ca)
		if !f.Valid() {
			apierror.BadRequest(w, "invalid cnh_alert filter (use expired or expiring)", nil)
			return
		}
		cnhAlert = &f
	}

	out, err := h.listDriversUC.Execute(r.Context(), tenantID, st, cnhAlert, r.URL.Query().Get("q"), p.Page, p.PerPage)
	if err != nil {
		h.handleError(w, err)
		return
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	items := make([]map[string]any, 0, len(out.Drivers))
	for i := range out.Drivers {
		_, ar, err := h.getDriverUC.Execute(r.Context(), tenantID, out.Drivers[i].ID)
		if err != nil {
			h.handleError(w, err)
			return
		}
		items = append(items, toDriverResponse(&out.Drivers[i], ar, today))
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
	today := time.Now().UTC().Truncate(24 * time.Hour)
	apierror.JSONData(w, http.StatusOK, toDriverResponse(d, activeRoutes, today))
}

type updateDriverRequest struct {
	Name                *string  `json:"name"`
	Document            *string  `json:"document"`
	CNHNumber           *string  `json:"cnh_number"`
	CNHExpiry           *string  `json:"cnh_expiry"`
	Email               *string  `json:"email"`
	Phone               *string  `json:"phone"`
	AddressStreet       *string  `json:"address_street"`
	AddressNumber       *string  `json:"address_number"`
	AddressNeighborhood *string  `json:"address_neighborhood"`
	AddressCity         *string  `json:"address_city"`
	AddressState        *string  `json:"address_state"`
	BaseLat             *float64 `json:"base_lat"`
	BaseLng             *float64 `json:"base_lng"`
	Notes               *string  `json:"notes"`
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
	var cnhExpiry *time.Time
	if req.CNHExpiry != nil && strings.TrimSpace(*req.CNHExpiry) != "" {
		t, err := time.Parse("2006-01-02", strings.TrimSpace(*req.CNHExpiry))
		if err != nil {
			apierror.BadRequest(w, "cnh_expiry must be YYYY-MM-DD", nil)
			return
		}
		cnhExpiry = &t
	}
	out, err := h.updateDriverUC.Execute(r.Context(), application.UpdateDriverInput{
		TenantID:            tenantID,
		ID:                  id,
		Name:                req.Name,
		Document:            req.Document,
		CNHNumber:           req.CNHNumber,
		CNHExpiry:           cnhExpiry,
		Email:               req.Email,
		Phone:               req.Phone,
		AddressStreet:       req.AddressStreet,
		AddressNumber:       req.AddressNumber,
		AddressNeighborhood: req.AddressNeighborhood,
		AddressCity:         req.AddressCity,
		AddressState:        req.AddressState,
		BaseLat:             req.BaseLat,
		BaseLng:             req.BaseLng,
		Notes:               req.Notes,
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
	today := time.Now().UTC().Truncate(24 * time.Hour)
	apierror.JSONData(w, http.StatusOK, toDriverResponse(d, activeRoutes, today))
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
	today := time.Now().UTC().Truncate(24 * time.Hour)
	resp := toDriverResponse(d, activeRoutes, today)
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

func (h *DriverHandler) listMonthlyCosts(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	did, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	var year *int
	if ys := strings.TrimSpace(r.URL.Query().Get("year")); ys != "" {
		y, err := strconv.Atoi(ys)
		if err != nil || y < 1900 || y > 3000 {
			apierror.BadRequest(w, "invalid year", nil)
			return
		}
		year = &y
	}
	includeHistory := strings.EqualFold(r.URL.Query().Get("include_history"), "true")
	list, err := h.listMonthlyCostsUC.Execute(r.Context(), tenantID, did, year, includeHistory)
	if err != nil {
		h.handleError(w, err)
		return
	}
	data := make([]map[string]any, 0, len(list))
	for i := range list {
		data = append(data, toMonthlyCostResponse(&list[i]))
	}
	apierror.JSONData(w, http.StatusOK, data)
}

type monthlyCostCreateRequest struct {
	YearMonth string  `json:"year_month"`
	Amount    string  `json:"amount"`
	Notes     *string `json:"notes"`
}

func (h *DriverHandler) createMonthlyCost(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	did, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	var req monthlyCostCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	c, err := h.createMonthlyCostUC.Execute(r.Context(), application.CreateMonthlyCostInput{
		TenantID:  tenantID,
		DriverID:  did,
		CreatedBy: userID,
		YearMonth: req.YearMonth,
		Amount:    req.Amount,
		Notes:     req.Notes,
	})
	if err != nil {
		h.handleError(w, err)
		return
	}
	apierror.JSONData(w, http.StatusCreated, toMonthlyCostResponse(c))
}

func (h *DriverHandler) getMonthlyCost(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	did, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	cid, ok := parseUUID(w, chi.URLParam(r, "cid"))
	if !ok {
		return
	}
	c, err := h.getMonthlyCostUC.Execute(r.Context(), tenantID, did, cid)
	if err != nil {
		h.handleError(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, toMonthlyCostResponse(c))
}

type monthlyCostCorrectRequest struct {
	Amount string  `json:"amount"`
	Notes  *string `json:"notes"`
}

func (h *DriverHandler) correctMonthlyCost(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	did, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	cid, ok := parseUUID(w, chi.URLParam(r, "cid"))
	if !ok {
		return
	}
	var req monthlyCostCorrectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	c, err := h.correctMonthlyCostUC.Execute(r.Context(), application.CorrectMonthlyCostInput{
		TenantID:  tenantID,
		DriverID:  did,
		CostID:    cid,
		CreatedBy: userID,
		Amount:    req.Amount,
		Notes:     req.Notes,
	})
	if err != nil {
		h.handleError(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, toMonthlyCostResponse(c))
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
	var mnf *domain.MonthlyCostNotFoundError
	if errors.As(err, &mnf) {
		apierror.NotFound(w, mnf.Error())
		return
	}
	var dup *domain.DuplicateDriverDocumentError
	if errors.As(err, &dup) {
		apierror.ConflictWithCode(w, "DUPLICATE_DOCUMENT", dup.Error())
		return
	}
	var mdup *domain.MonthlyCostDuplicateActiveError
	if errors.As(err, &mdup) {
		apierror.ConflictWithCode(w, "MONTHLY_COST_EXISTS", mdup.Error())
		return
	}
	var mss *domain.MonthlyCostAlreadySupersededError
	if errors.As(err, &mss) {
		apierror.UnprocessableEntityWithCode(w, "MONTHLY_COST_SUPERSEDED", mss.Error(), nil)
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
