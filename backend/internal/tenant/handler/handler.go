// Package handler wires HTTP routes for the Tenant bounded context.
// RBAC is enforced via middleware injected at the router level (module 02).
package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/platform/pagination"
	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/FlavioVilaca/tracking/internal/tenant/application"
	"github.com/FlavioVilaca/tracking/internal/tenant/domain"
)

// TenantHandler holds all use cases for the tenant context.
type TenantHandler struct {
	createTenantUC       *application.CreateTenantUseCase
	getTenantUC          *application.GetTenantUseCase
	listTenantsUC        *application.ListTenantsUseCase
	updateTenantUC       *application.UpdateTenantUseCase
	updateStatusUC       *application.UpdateTenantStatusUseCase
	getTenantConfigUC    *application.GetTenantConfigUseCase
	updateTenantConfigUC *application.UpdateTenantConfigUseCase

	ibge      domain.IbgeMunicipioRepository
	permCache middleware.PermissionCache
}

// New creates a TenantHandler with all use cases wired. permCache is used to
// enforce atomic permissions per verb (tenant.create, tenant.read, tenant.manage).
func New(repo domain.TenantRepository, ibge domain.IbgeMunicipioRepository, permCache middleware.PermissionCache, audit auditdomain.Recorder) *TenantHandler {
	return &TenantHandler{
		createTenantUC:       application.NewCreateTenantUseCase(repo, ibge, audit),
		getTenantUC:          application.NewGetTenantUseCase(repo),
		listTenantsUC:        application.NewListTenantsUseCase(repo),
		updateTenantUC:       application.NewUpdateTenantUseCase(repo, ibge, audit),
		updateStatusUC:       application.NewUpdateTenantStatusUseCase(repo, audit),
		getTenantConfigUC:    application.NewGetTenantConfigUseCase(repo),
		updateTenantConfigUC: application.NewUpdateTenantConfigUseCase(repo, audit),
		ibge:                 ibge,
		permCache:            permCache,
	}
}

// Routes registers all tenant routes with per-verb RBAC (RN-01.1):
//
//   - POST /                    → platform scope + tenant.create
//   - GET  /                    → platform scope + tenant.read
//   - GET  /{id}                → own tenant or platform + tenant.read
//   - PUT  /{id}                → own tenant or platform + tenant.manage
//   - PATCH /{id}/status        → platform scope + tenant.manage (suspensão cross-tenant)
//   - GET  /{id}/config         → own tenant or platform + tenant.read
//   - PUT  /{id}/config         → own tenant or platform + tenant.manage
//
// The caller must still wrap the mount with DualIssuerJWT so that role and
// tenant_id are present in the context.
func (h *TenantHandler) Routes() http.Handler {
	r := chi.NewRouter()

	pCreate := middleware.RequirePermission("tenant.create", h.permCache)
	pRead := middleware.RequirePermission("tenant.read", h.permCache)
	pManage := middleware.RequirePermission("tenant.manage", h.permCache)

	// Platform-only endpoints: create + list across tenants.
	r.With(middleware.RequirePlatformScope, pCreate).Post("/", h.create)
	r.With(middleware.RequirePlatformScope, pRead).Get("/", h.list)

	// Suspender/reativar tenants é ato da plataforma (RN-01.1 §suspensão).
	r.With(middleware.RequirePlatformScope, pManage).Patch("/{id}/status", h.updateStatus)

	// Endpoints que aceitam próprio tenant OU plataforma.
	r.With(middleware.RequireOwnTenantOrPlatform, pRead).Get("/{id}", h.get)
	r.With(middleware.RequireOwnTenantOrPlatform, pManage).Put("/{id}", h.update)
	r.With(middleware.RequireOwnTenantOrPlatform, pRead).Get("/{id}/config", h.getConfig)
	r.With(middleware.RequireOwnTenantOrPlatform, pManage).Put("/{id}/config", h.updateConfig)

	// RN-01.7: no physical delete.
	r.Delete("/{id}", func(w http.ResponseWriter, r *http.Request) {
		apierror.MethodNotAllowed(w, "DELETE is not allowed for tenants")
	})

	return r
}

// ibgeMunicipioResponseItem is the JSON shape for GET /api/v1/ibge/municipios.
type ibgeMunicipioResponseItem struct {
	CodigoIBGE int    `json:"codigo_ibge"`
	UF         string `json:"uf"`
	Nome       string `json:"nome"`
}

// BrazilTimezones serves GET /api/v1/meta/brazil-timezones (mount with tenant.read).
func (h *TenantHandler) BrazilTimezones() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		apierror.JSONData(w, http.StatusOK, domain.BrazilTimezonesForAPI())
	}
}

// ListIbgeMunicipios serves GET /api/v1/ibge/municipios?uf=XX (mount with tenant.read).
func (h *TenantHandler) ListIbgeMunicipios() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uf := strings.TrimSpace(r.URL.Query().Get("uf"))
		if uf == "" {
			apierror.BadRequest(w, "query parameter uf is required", nil)
			return
		}
		if !domain.IsValidBrazilUF(uf) {
			apierror.BadRequest(w, "validation failed", []apierror.FieldError{
				{Field: "uf", Rule: "invalid", Message: "uf must be a valid Brazilian state code"},
			})
			return
		}
		ufUpper := strings.ToUpper(uf)
		list, err := h.ibge.ListByUF(r.Context(), ufUpper)
		if err != nil {
			apierror.Handle(w, err)
			return
		}
		out := make([]ibgeMunicipioResponseItem, len(list))
		for i := range list {
			out[i] = ibgeMunicipioResponseItem{
				CodigoIBGE: list[i].CodigoIBGE,
				UF:         list[i].UF,
				Nome:       list[i].Nome,
			}
		}
		apierror.JSONData(w, http.StatusOK, out)
	}
}

// POST /tenants
func (h *TenantHandler) create(w http.ResponseWriter, r *http.Request) {
	var req createTenantRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}

	if errs := validateCreateRequest(req); len(errs) > 0 {
		apierror.BadRequest(w, "validation failed", errs)
		return
	}

	phoneNorm, err := domain.NormalizeBrazilPhone(req.Phone)
	if err != nil {
		apierror.BadRequest(w, "validation failed", []apierror.FieldError{
			{Field: "phone", Rule: "invalid_phone", Message: err.Error()},
		})
		return
	}

	out, err := h.createTenantUC.Execute(r.Context(), application.CreateTenantInput{
		Name:                strings.TrimSpace(req.Name),
		LegalName:           strings.TrimSpace(req.LegalName),
		Document:            strings.TrimSpace(req.Document),
		Email:               strings.ToLower(strings.TrimSpace(req.Email)),
		Phone:               phoneNorm,
		Slug:                strings.TrimSpace(req.Slug),
		AddressStreet:       strings.TrimSpace(req.AddressStreet),
		AddressNumber:       strings.TrimSpace(req.AddressNumber),
		AddressComplement:   strings.TrimSpace(req.AddressComplement),
		AddressNeighborhood: strings.TrimSpace(req.AddressNeighborhood),
		AddressCity:         strings.TrimSpace(req.AddressCity),
		AddressState:        strings.ToUpper(strings.TrimSpace(req.AddressState)),
		AddressZip:          strings.TrimSpace(req.AddressZip),
		Lat:                 req.Lat,
		Lng:                 req.Lng,
		Notes:               strings.TrimSpace(req.Notes),
		Timezone:            strings.TrimSpace(req.Timezone),
		IbgeMunicipioID:     req.IbgeMunicipioID,
	})
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	apierror.JSONData(w, http.StatusCreated, createTenantResponse{
		Tenant: toTenantResponse(out.Tenant),
		Config: toConfigResponse(out.Config),
	})
}

// GET /tenants
func (h *TenantHandler) list(w http.ResponseWriter, r *http.Request) {
	p := pagination.ParseParams(r)

	var statusFilter *domain.TenantStatus
	if s := r.URL.Query().Get("status"); s != "" {
		ts := domain.TenantStatus(s)
		if !ts.Valid() {
			apierror.BadRequest(w, "invalid status filter; allowed: active, suspended", nil)
			return
		}
		statusFilter = &ts
	}

	out, err := h.listTenantsUC.Execute(r.Context(), application.ListTenantsInput{
		Status: statusFilter,
		Page:   p.Page,
		Limit:  p.PerPage,
	})
	if err != nil {
		apierror.Handle(w, err)
		return
	}

	// Mesmo contrato que GET /tenants/{id}: domain.Tenant não tem json tags —
	// serializar o domínio cru emite PascalCase e quebra o SPA (snake_case).
	items := make([]tenantResponse, len(out.Tenants))
	for i := range out.Tenants {
		items[i] = toTenantResponse(&out.Tenants[i])
	}
	resp := pagination.NewResult(items, out.Total, p)
	apierror.JSON(w, http.StatusOK, resp)
}

// GET /tenants/{id}
func (h *TenantHandler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	t, err := h.getTenantUC.Execute(r.Context(), id)
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	apierror.JSONData(w, http.StatusOK, toTenantResponse(t))
}

// PUT /tenants/{id}
func (h *TenantHandler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	var req updateTenantRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}

	if errs := validateUpdateRequest(req); len(errs) > 0 {
		apierror.BadRequest(w, "validation failed", errs)
		return
	}

	phoneNorm, err := domain.NormalizeBrazilPhone(req.Phone)
	if err != nil {
		apierror.BadRequest(w, "validation failed", []apierror.FieldError{
			{Field: "phone", Rule: "invalid_phone", Message: err.Error()},
		})
		return
	}

	t, err := h.updateTenantUC.Execute(r.Context(), application.UpdateTenantInput{
		ID:                  id,
		Name:                strings.TrimSpace(req.Name),
		LegalName:           strings.TrimSpace(req.LegalName),
		Email:               strings.ToLower(strings.TrimSpace(req.Email)),
		Phone:               phoneNorm,
		AddressStreet:       strings.TrimSpace(req.AddressStreet),
		AddressNumber:       strings.TrimSpace(req.AddressNumber),
		AddressComplement:   strings.TrimSpace(req.AddressComplement),
		AddressNeighborhood: strings.TrimSpace(req.AddressNeighborhood),
		AddressCity:         strings.TrimSpace(req.AddressCity),
		AddressState:        strings.ToUpper(strings.TrimSpace(req.AddressState)),
		AddressZip:          strings.TrimSpace(req.AddressZip),
		Lat:                 req.Lat,
		Lng:                 req.Lng,
		Notes:               strings.TrimSpace(req.Notes),
		Timezone:            strings.TrimSpace(req.Timezone),
		IbgeMunicipioID:     req.IbgeMunicipioID,
	})
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	apierror.JSONData(w, http.StatusOK, toTenantResponse(t))
}

// PATCH /tenants/{id}/status
func (h *TenantHandler) updateStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	var req updateStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}

	status := domain.TenantStatus(strings.TrimSpace(req.Status))

	t, err := h.updateStatusUC.Execute(r.Context(), application.UpdateTenantStatusInput{
		ID:     id,
		Status: status,
	})
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	apierror.JSONData(w, http.StatusOK, toTenantResponse(t))
}

// GET /tenants/{id}/config
func (h *TenantHandler) getConfig(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	cfg, err := h.getTenantConfigUC.Execute(r.Context(), id)
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	apierror.JSONData(w, http.StatusOK, toConfigResponse(cfg))
}

// PUT /tenants/{id}/config
func (h *TenantHandler) updateConfig(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	var req updateConfigRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}

	cfg, err := h.updateTenantConfigUC.Execute(r.Context(), application.UpdateTenantConfigInput{
		TenantID:                id,
		MaxRouteDurationMin:     req.MaxRouteDurationMin,
		DefaultArrivalBufferMin: req.DefaultArrivalBufferMin,
		MinStopDistanceM:        req.MinStopDistanceM,
		GPSIntervalRouteS:       req.GPSIntervalRouteS,
		GPSIntervalIdleS:        req.GPSIntervalIdleS,
	})
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	apierror.JSONData(w, http.StatusOK, toConfigResponse(cfg))
}

// ── Helpers ───────────────────────────────────────────────────

func parseUUID(w http.ResponseWriter, s string) (uuid.UUID, bool) {
	id, err := uuid.Parse(s)
	if err != nil {
		apierror.BadRequest(w, "invalid UUID in path", nil)
		return uuid.UUID{}, false
	}
	return id, true
}

func (h *TenantHandler) handleDomainError(w http.ResponseWriter, err error) {
	var nfe *domain.TenantNotFoundError
	if errors.As(err, &nfe) {
		apierror.NotFound(w, nfe.Error())
		return
	}

	var dup *domain.DuplicateDocumentError
	if errors.As(err, &dup) {
		apierror.ConflictWithCode(w, "DUPLICATE_DOCUMENT", dup.Error())
		return
	}

	var dupName *domain.DuplicateTenantNameError
	if errors.As(err, &dupName) {
		apierror.ConflictWithCode(w, "DUPLICATE_TENANT_NAME", dupName.Error())
		return
	}

	var dupLegal *domain.DuplicateTenantLegalNameError
	if errors.As(err, &dupLegal) {
		apierror.ConflictWithCode(w, "DUPLICATE_TENANT_LEGAL_NAME", dupLegal.Error())
		return
	}

	var dupSlug *domain.DuplicateSlugError
	if errors.As(err, &dupSlug) {
		apierror.ConflictWithCode(w, "DUPLICATE_SLUG", dupSlug.Error())
		return
	}

	var val *domain.ValidationError
	if errors.As(err, &val) {
		apierror.BadRequest(w, "validation failed", []apierror.FieldError{
			{Field: val.Field, Rule: val.Rule, Message: val.Message},
		})
		return
	}

	var inv *domain.InvalidCNPJError
	if errors.As(err, &inv) {
		apierror.BadRequest(w, inv.Error(), nil)
		return
	}

	var unk *domain.UnknownIbgeMunicipioError
	if errors.As(err, &unk) {
		apierror.BadRequest(w, "validation failed", []apierror.FieldError{
			{Field: "ibge_municipio_id", Rule: "unknown", Message: unk.Error()},
		})
		return
	}

	var tz *domain.InvalidTimezoneError
	if errors.As(err, &tz) {
		apierror.UnprocessableEntity(w, tz.Error())
		return
	}

	var invStat *domain.InvalidTenantStatusError
	if errors.As(err, &invStat) {
		apierror.UnprocessableEntityWithCode(w, "INVALID_TENANT_STATUS", invStat.Error(), map[string]any{
			"allowed": invStat.Allowed,
		})
		return
	}

	var rng *domain.InvalidConfigRangeError
	if errors.As(err, &rng) {
		apierror.BadRequest(w, rng.Error(), nil)
		return
	}

	apierror.Handle(w, err)
}

func validateCreateRequest(req createTenantRequest) []apierror.FieldError {
	var errs []apierror.FieldError
	if strings.TrimSpace(req.Name) == "" {
		errs = append(errs, apierror.FieldError{Field: "name", Rule: "required", Message: "name is required"})
	}
	if strings.TrimSpace(req.LegalName) == "" {
		errs = append(errs, apierror.FieldError{Field: "legal_name", Rule: "required", Message: "legal_name is required"})
	}
	if strings.TrimSpace(req.Document) == "" {
		errs = append(errs, apierror.FieldError{Field: "document", Rule: "required", Message: "document (CNPJ) is required"})
	}
	if strings.TrimSpace(req.Email) == "" {
		errs = append(errs, apierror.FieldError{Field: "email", Rule: "required", Message: "email is required"})
	}
	if strings.TrimSpace(req.Phone) == "" {
		errs = append(errs, apierror.FieldError{Field: "phone", Rule: "required", Message: "phone is required"})
	}
	if strings.TrimSpace(req.Slug) == "" {
		errs = append(errs, apierror.FieldError{Field: "slug", Rule: "required", Message: "slug is required"})
	}
	if strings.TrimSpace(req.Timezone) == "" {
		errs = append(errs, apierror.FieldError{Field: "timezone", Rule: "required", Message: "timezone is required"})
	}
	if req.IbgeMunicipioID <= 0 {
		errs = append(errs, apierror.FieldError{Field: "ibge_municipio_id", Rule: "required", Message: "ibge_municipio_id is required"})
	}
	if strings.TrimSpace(req.AddressStreet) == "" {
		errs = append(errs, apierror.FieldError{Field: "address_street", Rule: "required", Message: "address_street is required"})
	}
	if strings.TrimSpace(req.AddressNumber) == "" {
		errs = append(errs, apierror.FieldError{Field: "address_number", Rule: "required", Message: "address_number is required"})
	}
	if strings.TrimSpace(req.AddressNeighborhood) == "" {
		errs = append(errs, apierror.FieldError{Field: "address_neighborhood", Rule: "required", Message: "address_neighborhood is required"})
	}
	if strings.TrimSpace(req.AddressCity) == "" {
		errs = append(errs, apierror.FieldError{Field: "address_city", Rule: "required", Message: "address_city is required"})
	}
	if strings.TrimSpace(req.AddressState) == "" {
		errs = append(errs, apierror.FieldError{Field: "address_state", Rule: "required", Message: "address_state is required"})
	}
	if strings.TrimSpace(req.AddressZip) == "" {
		errs = append(errs, apierror.FieldError{Field: "address_zip", Rule: "required", Message: "address_zip is required"})
	}
	return errs
}

func validateUpdateRequest(req updateTenantRequest) []apierror.FieldError {
	var errs []apierror.FieldError
	if strings.TrimSpace(req.Name) == "" {
		errs = append(errs, apierror.FieldError{Field: "name", Rule: "required", Message: "name is required"})
	}
	if strings.TrimSpace(req.LegalName) == "" {
		errs = append(errs, apierror.FieldError{Field: "legal_name", Rule: "required", Message: "legal_name is required"})
	}
	if strings.TrimSpace(req.Email) == "" {
		errs = append(errs, apierror.FieldError{Field: "email", Rule: "required", Message: "email is required"})
	}
	if strings.TrimSpace(req.Phone) == "" {
		errs = append(errs, apierror.FieldError{Field: "phone", Rule: "required", Message: "phone is required"})
	}
	if req.IbgeMunicipioID <= 0 {
		errs = append(errs, apierror.FieldError{Field: "ibge_municipio_id", Rule: "required", Message: "ibge_municipio_id is required"})
	}
	if strings.TrimSpace(req.AddressStreet) == "" {
		errs = append(errs, apierror.FieldError{Field: "address_street", Rule: "required", Message: "address_street is required"})
	}
	if strings.TrimSpace(req.AddressNumber) == "" {
		errs = append(errs, apierror.FieldError{Field: "address_number", Rule: "required", Message: "address_number is required"})
	}
	if strings.TrimSpace(req.AddressNeighborhood) == "" {
		errs = append(errs, apierror.FieldError{Field: "address_neighborhood", Rule: "required", Message: "address_neighborhood is required"})
	}
	if strings.TrimSpace(req.AddressCity) == "" {
		errs = append(errs, apierror.FieldError{Field: "address_city", Rule: "required", Message: "address_city is required"})
	}
	if strings.TrimSpace(req.AddressState) == "" {
		errs = append(errs, apierror.FieldError{Field: "address_state", Rule: "required", Message: "address_state is required"})
	}
	if strings.TrimSpace(req.AddressZip) == "" {
		errs = append(errs, apierror.FieldError{Field: "address_zip", Rule: "required", Message: "address_zip is required"})
	}
	return errs
}
