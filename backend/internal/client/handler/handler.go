// Package handler wires HTTP routes for the Client bounded context (module 03).
//
// Route layout (mounted in cmd/api/main.go):
//
//	/api/v1/clients                → ClientHandler.Routes()
//	  POST   /                                            ← create client
//	  GET    /                                            ← list clients
//	  GET    /{id}                                        ← get client (+ active_contracts if allowed)
//	  PUT    /{id}                                        ← update client (identity + slug immutable)
//	  PATCH  /{id}/status                                 ← reactivate/deactivate
//	  POST   /{id}/revenue-contracts                      ← create contract (N per client allowed, v3.0)
//	  GET    /{id}/revenue-contracts                      ← list contracts of a client
//	  GET    /{id}/revenue-contracts/suggest-code         ← suggest next C-<slug>-<NNNN> (RN-03.17)
//
//	/api/v1/revenue-contracts      → ClientHandler.RevenueContractRoutes()
//	  GET    /{id}                                        ← get contract header (+latest_version+coverage)
//	  DELETE /{id}                                        ← terminate contract
//	  GET    /{id}/versions                               ← list addendums
//	  POST   /{id}/versions                               ← append value_change addendum
//	  GET    /{id}/coverage                               ← list coverage rows (active + history)
//	  POST   /{id}/coverage                               ← attach route (route_added addendum + open coverage)
//	  DELETE /{id}/coverage/{routeId}                     ← detach route (route_removed addendum + close coverage)
//
//	/api/v1/routes                 → ClientHandler.MountRouteRevenueContract (mux partilhado com M08/M07)
//	  GET    /{id}/revenue-contract                       ← helper: active coverage for a route
package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/client/application"
	"github.com/FlavioVilaca/tracking/internal/client/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/database"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/platform/pagination"
)

// ClientHandler holds all use cases for the client context.
type ClientHandler struct {
	// Client use cases
	createClientUC      *application.CreateClientUseCase
	getClientUC         *application.GetClientUseCase
	listClientsUC       *application.ListClientsUseCase
	updateClientUC      *application.UpdateClientUseCase
	patchClientStatusUC *application.PatchClientStatusUseCase

	// Contract header / lifecycle
	createContractUC    *application.CreateRevenueContractUseCase
	terminateContractUC *application.TerminateRevenueContractUseCase
	getContractUC       *application.GetRevenueContractByIDUseCase
	listContractsUC     *application.ListRevenueContractsUseCase
	suggestCodeUC       *application.SuggestContractCodeUseCase

	// Addendums / coverage
	appendVersionUC    *application.AppendContractValueChangeUseCase
	listVersionsUC     *application.ListContractVersionsUseCase
	attachRouteUC      *application.AttachRouteUseCase
	detachRouteUC      *application.DetachRouteUseCase
	listCoverageUC     *application.ListContractCoverageUseCase
	routeContractUC    *application.GetContractCoverageForRouteUseCase
	getLatestVersionFn         func(ctx context.Context, tenantID, contractID uuid.UUID) (*domain.RevenueContractVersion, error)
	getLatestVersionsBatchFn   func(ctx context.Context, tenantID uuid.UUID, contractIDs []uuid.UUID) (map[uuid.UUID]*domain.RevenueContractVersion, error)

	// Cross-cutting
	clientRepo   domain.ClientRepository
	contractRepo domain.RevenueContractRepository
	permCache    middleware.PermissionCache
}

// New creates a ClientHandler. All dependencies are explicit; the handler does
// not create repositories or sequencers itself (wiring is in cmd/api/main.go).
func New(
	clientRepo domain.ClientRepository,
	contractRepo domain.RevenueContractRepository,
	versionRepo domain.RevenueContractVersionRepository,
	coverageRepo domain.RouteCoverageRepository,
	opStatusPort domain.RouteOperationalStatusPort,
	codeSequencer domain.RevenueContractCodeSequencer,
	txManager database.TxManager,
	permCache middleware.PermissionCache,
) *ClientHandler {
	return &ClientHandler{
		createClientUC:      application.NewCreateClientUseCase(clientRepo),
		getClientUC:         application.NewGetClientUseCase(clientRepo),
		listClientsUC:       application.NewListClientsUseCase(clientRepo),
		updateClientUC:      application.NewUpdateClientUseCase(clientRepo),
		patchClientStatusUC: application.NewPatchClientStatusUseCase(clientRepo),

		createContractUC:    application.NewCreateRevenueContractUseCase(clientRepo, contractRepo, versionRepo, coverageRepo, opStatusPort, txManager),
		terminateContractUC: application.NewTerminateRevenueContractUseCase(contractRepo, coverageRepo, opStatusPort, txManager),
		getContractUC:       application.NewGetRevenueContractByIDUseCase(contractRepo),
		listContractsUC:     application.NewListRevenueContractsUseCase(contractRepo),
		suggestCodeUC:       application.NewSuggestContractCodeUseCase(clientRepo, codeSequencer),

		appendVersionUC: application.NewAppendContractValueChangeUseCase(contractRepo, versionRepo, txManager),
		listVersionsUC:  application.NewListContractVersionsUseCase(versionRepo),
		attachRouteUC:   application.NewAttachRouteUseCase(contractRepo, versionRepo, coverageRepo, opStatusPort, txManager),
		detachRouteUC:   application.NewDetachRouteUseCase(contractRepo, versionRepo, coverageRepo, opStatusPort, txManager),
		listCoverageUC:  application.NewListContractCoverageUseCase(coverageRepo),
		routeContractUC: application.NewGetContractCoverageForRouteUseCase(coverageRepo),

		// GetLatest is used on single-contract reads; batch on list endpoints.
		getLatestVersionFn:       versionRepo.GetLatest,
		getLatestVersionsBatchFn: versionRepo.GetLatestForContracts,

		clientRepo:   clientRepo,
		contractRepo: contractRepo,
		permCache:    permCache,
	}
}

// ─── Router 2: /api/v1/revenue-contracts ─────────────────────────────────────

func (h *ClientHandler) RevenueContractRoutes() http.Handler {
	r := chi.NewRouter()
	r.Use(h.requireTenantBinding)

	r.With(middleware.RequirePermission("client.read", h.permCache)).
		Get("/{id}", h.getRevenueContract)
	r.With(middleware.RequirePermission("revenue.manage", h.permCache)).
		Delete("/{id}", h.terminateRevenueContract)

	r.With(middleware.RequirePermission("client.read", h.permCache)).
		Get("/{id}/versions", h.listContractVersions)
	r.With(middleware.RequirePermission("revenue.manage", h.permCache)).
		Post("/{id}/versions", h.appendContractVersion)

	r.With(middleware.RequirePermission("client.read", h.permCache)).
		Get("/{id}/coverage", h.listContractCoverage)
	r.With(middleware.RequirePermission("revenue.manage", h.permCache)).
		Post("/{id}/coverage", h.attachRouteCoverage)
	r.With(middleware.RequirePermission("revenue.manage", h.permCache)).
		Delete("/{id}/coverage/{routeId}", h.detachRouteCoverage)

	return r
}

// ─── Router 3: /api/v1/routes helpers ────────────────────────────────────────
//
// Regista-se no mesmo chi.Router que o módulo 08 (Mount("/", routeH.Routes())) —
// não usar um segundo Mount("/", …) nesse mux (chi panic).

// MountRouteRevenueContract adds GET /{id}/revenue-contract to the routes API mux.
func (h *ClientHandler) MountRouteRevenueContract(r chi.Router) {
	r.With(h.requireTenantBinding, middleware.RequirePermission("route.read", h.permCache)).
		Get("/{id}/revenue-contract", h.getRouteRevenueContract)
}

// RouteHelperRoutes returns a standalone router (tests or mounts where only this subtree exists).
func (h *ClientHandler) RouteHelperRoutes() http.Handler {
	sub := chi.NewRouter()
	h.MountRouteRevenueContract(sub)
	return sub
}

// ─── Common middleware ──────────────────────────────────────────────────────

func (h *ClientHandler) requireTenantBinding(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tid, ok := middleware.TenantIDFromContextOK(r.Context())
		if !ok || tid == uuid.Nil {
			apierror.Forbidden(w, "tenant context required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ─── Client endpoints ───────────────────────────────────────────────────────

func (h *ClientHandler) createClient(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())

	var req createClientRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}

	out, err := h.createClientUC.Execute(r.Context(), application.CreateClientInput{
		TenantID:            tenantID,
		Name:                req.Name,
		LegalName:           req.LegalName,
		Document:            req.Document,
		AddressStreet:       req.AddressStreet,
		AddressNumber:       req.AddressNumber,
		AddressComplement:   req.AddressComplement,
		AddressNeighborhood: req.AddressNeighborhood,
		AddressCity:         req.AddressCity,
		AddressState:        req.AddressState,
		AddressZip:          req.AddressZip,
		Lat:                 req.Lat,
		Lng:                 req.Lng,
		Notes:               req.Notes,
		Phone:               req.Phone,
	})
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	apierror.JSONData(w, http.StatusCreated, toClientResponseWithOverrides(out.Client, 0, 0))
}

func (h *ClientHandler) listClients(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	p := pagination.ParseParams(r)

	var statusFilter *domain.ClientStatus
	if s := r.URL.Query().Get("status"); s != "" {
		cs := domain.ClientStatus(s)
		if !cs.Valid() {
			apierror.BadRequest(w, "invalid status filter; allowed: active, inactive", nil)
			return
		}
		statusFilter = &cs
	}

	picklist := r.URL.Query().Get("picklist") == "true"

	out, err := h.listClientsUC.Execute(r.Context(), application.ListClientsInput{
		TenantID: tenantID,
		Status:   statusFilter,
		Page:     p.Page,
		Limit:    p.PerPage,
		Picklist: picklist,
	})
	if err != nil {
		apierror.Handle(w, err)
		return
	}

	if picklist {
		items := make([]clientPicklistResponse, len(out.Clients))
		for i := range out.Clients {
			items[i] = toClientPicklistResponse(&out.Clients[i])
		}
		resp := pagination.NewResult(items, out.Total, p)
		apierror.JSON(w, http.StatusOK, resp)
		return
	}

	items := make([]clientResponse, len(out.Clients))
	for i := range out.Clients {
		items[i] = toClientResponse(&out.Clients[i])
	}
	resp := pagination.NewResult(items, out.Total, p)
	apierror.JSON(w, http.StatusOK, resp)
}

func (h *ClientHandler) getClient(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	c, err := h.getClientUC.Execute(r.Context(), tenantID, id)
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	activeCount, _ := h.contractRepo.CountActiveByClient(r.Context(), tenantID, id)
	routeCount := h.publishedRoutesCount(r.Context(), tenantID, id)

	canSee, err := h.revenueContractValuesVisible(r.Context())
	if err != nil {
		apierror.InternalServerError(w)
		return
	}

	base := toClientResponseWithOverrides(c, activeCount, routeCount)
	if !canSee {
		apierror.JSONData(w, http.StatusOK, base)
		return
	}

	activeContracts, err := h.listContractsUC.Execute(r.Context(), application.ListRevenueContractsInput{
		TenantID:       tenantID,
		ClientID:       id,
		IncludeHistory: false,
	})
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	resp := clientWithContractsResponse{clientResponse: base}
	resp.ActiveContracts = h.hydrateContractsForList(r.Context(), tenantID, activeContracts.Contracts, canSee)
	apierror.JSONData(w, http.StatusOK, resp)
}

func (h *ClientHandler) updateClient(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	var req updateClientRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}

	c, err := h.updateClientUC.Execute(r.Context(), application.UpdateClientInput{
		TenantID:            tenantID,
		ID:                  id,
		Name:                req.Name,
		LegalName:           req.LegalName,
		Document:            req.Document,
		AddressStreet:       req.AddressStreet,
		AddressNumber:       req.AddressNumber,
		AddressComplement:   req.AddressComplement,
		AddressNeighborhood: req.AddressNeighborhood,
		AddressCity:         req.AddressCity,
		AddressState:        req.AddressState,
		AddressZip:          req.AddressZip,
		Lat:                 req.Lat,
		Lng:                 req.Lng,
		Notes:               req.Notes,
		Phone:               req.Phone,
	})
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	activeCount, _ := h.contractRepo.CountActiveByClient(r.Context(), tenantID, id)
	routeCount := h.publishedRoutesCount(r.Context(), tenantID, id)
	apierror.JSONData(w, http.StatusOK, toClientResponseWithOverrides(c, activeCount, routeCount))
}

func (h *ClientHandler) patchClientStatus(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	id, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	var req patchClientStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}

	status := domain.ClientStatus(req.Status)
	if !status.Valid() {
		apierror.BadRequest(w, "invalid status; allowed: active, inactive", nil)
		return
	}

	c, err := h.patchClientStatusUC.Execute(r.Context(), application.PatchClientStatusInput{
		TenantID: tenantID,
		ID:       id,
		Status:   status,
	})
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	activeCount, _ := h.contractRepo.CountActiveByClient(r.Context(), tenantID, id)
	routeCount := h.publishedRoutesCount(r.Context(), tenantID, id)
	apierror.JSONData(w, http.StatusOK, toClientResponseWithOverrides(c, activeCount, routeCount))
}

// ─── Revenue contract endpoints ─────────────────────────────────────────────

func (h *ClientHandler) createRevenueContract(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	clientID, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	var req createRevenueContractRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}

	if strings.TrimSpace(req.Code) == "" {
		apierror.BadRequest(w, "code is required", []apierror.FieldError{
			{Field: "code", Rule: "required", Message: "code is required (RN-03.17)"},
		})
		return
	}
	if strings.TrimSpace(req.Modality) == "" {
		apierror.BadRequest(w, "modality is required", []apierror.FieldError{
			{Field: "modality", Rule: "required", Message: "modality is required"},
		})
		return
	}

	effectiveFrom, ok := parseISODate(w, "effective_from", req.EffectiveFrom)
	if !ok {
		return
	}

	out, err := h.createContractUC.Execute(r.Context(), application.CreateRevenueContractInput{
		TenantID:      tenantID,
		ClientID:      clientID,
		CreatedBy:     userID,
		Code:          req.Code,
		Modality:      domain.RevenueContractModality(req.Modality),
		Currency:      req.Currency,
		EffectiveFrom: effectiveFrom,
		UnitValue:     req.UnitValue,
		GlobalValue:   req.GlobalValue,
		RouteIDs:                 req.RouteIDs,
		Notes:                    req.Notes,
		ContractedRouteCount:     req.ContractedRouteCount,
		AllowedVehicleCategories: req.AllowedVehicleCategories,
	})
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	canSee, err := h.revenueContractValuesVisible(r.Context())
	if err != nil {
		apierror.InternalServerError(w)
		return
	}

	resp := serializeContract(out.Contract)
	if out.InitialVersion != nil {
		v := serializeVersion(out.InitialVersion, canSee)
		resp.LatestVersion = &v
	}
	if len(out.OpenedCoverages) > 0 {
		resp.Coverage = make([]routeCoverageResponse, 0, len(out.OpenedCoverages))
		for i := range out.OpenedCoverages {
			resp.Coverage = append(resp.Coverage, serializeCoverage(&out.OpenedCoverages[i]))
		}
	}
	apierror.JSONData(w, http.StatusCreated, resp)
}

func (h *ClientHandler) listRevenueContracts(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	clientID, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	includeHistory := r.URL.Query().Get("include_history") == "true"

	out, err := h.listContractsUC.Execute(r.Context(), application.ListRevenueContractsInput{
		TenantID:       tenantID,
		ClientID:       clientID,
		IncludeHistory: includeHistory,
	})
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	canSee, err := h.revenueContractValuesVisible(r.Context())
	if err != nil {
		apierror.InternalServerError(w)
		return
	}

	apierror.JSONData(w, http.StatusOK, h.hydrateContractsForList(r.Context(), tenantID, out.Contracts, canSee))
}

func (h *ClientHandler) suggestContractCode(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	clientID, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	code, err := h.suggestCodeUC.Execute(r.Context(), application.SuggestContractCodeInput{
		TenantID: tenantID,
		ClientID: clientID,
	})
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	apierror.JSONData(w, http.StatusOK, suggestContractCodeResponse{SuggestedCode: code})
}

func (h *ClientHandler) getRevenueContract(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	contractID, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	rc, err := h.getContractUC.Execute(r.Context(), tenantID, contractID)
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	canSee, err := h.revenueContractValuesVisible(r.Context())
	if err != nil {
		apierror.InternalServerError(w)
		return
	}

	apierror.JSONData(w, http.StatusOK, h.hydrateContract(r.Context(), tenantID, rc, canSee))
}

func (h *ClientHandler) terminateRevenueContract(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	contractID, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	var req terminateRevenueContractRequest
	// Body is optional (DELETE semantics); ignore decode errors for empty bodies.
	_ = json.NewDecoder(r.Body).Decode(&req)

	var effectiveUntil time.Time
	if strings.TrimSpace(req.EffectiveUntil) != "" {
		var ok bool
		effectiveUntil, ok = parseISODate(w, "effective_until", req.EffectiveUntil)
		if !ok {
			return
		}
	}

	err := h.terminateContractUC.Execute(r.Context(), application.TerminateRevenueContractInput{
		TenantID:       tenantID,
		ContractID:     contractID,
		EffectiveUntil: effectiveUntil,
	})
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ─── Versions ───────────────────────────────────────────────────────────────

func (h *ClientHandler) listContractVersions(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	contractID, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	versions, err := h.listVersionsUC.Execute(r.Context(), tenantID, contractID)
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	canSee, err := h.revenueContractValuesVisible(r.Context())
	if err != nil {
		apierror.InternalServerError(w)
		return
	}

	items := make([]revenueContractVersionResponse, 0, len(versions))
	for i := range versions {
		items = append(items, serializeVersion(&versions[i], canSee))
	}
	apierror.JSONData(w, http.StatusOK, items)
}

func (h *ClientHandler) appendContractVersion(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	contractID, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	var req appendContractVersionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}

	effectiveFrom, ok := parseISODate(w, "effective_from", req.EffectiveFrom)
	if !ok {
		return
	}

	out, err := h.appendVersionUC.Execute(r.Context(), application.AppendContractValueChangeInput{
		TenantID:      tenantID,
		ContractID:    contractID,
		CreatedBy:     userID,
		EffectiveFrom: effectiveFrom,
		UnitValue:     req.UnitValue,
		GlobalValue:   req.GlobalValue,
		Notes:         req.Notes,
	})
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	canSee, err := h.revenueContractValuesVisible(r.Context())
	if err != nil {
		apierror.InternalServerError(w)
		return
	}
	apierror.JSONData(w, http.StatusCreated, serializeVersion(out.Version, canSee))
}

// ─── Coverage ───────────────────────────────────────────────────────────────

func (h *ClientHandler) listContractCoverage(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	contractID, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	includeHistory := r.URL.Query().Get("include_history") == "true"

	items, err := h.listCoverageUC.Execute(r.Context(), application.ListContractCoverageInput{
		TenantID:       tenantID,
		ContractID:     contractID,
		IncludeHistory: includeHistory,
	})
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	out := make([]routeCoverageResponse, 0, len(items))
	for i := range items {
		out = append(out, serializeCoverage(&items[i]))
	}
	apierror.JSONData(w, http.StatusOK, out)
}

func (h *ClientHandler) attachRouteCoverage(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	contractID, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	var req attachRouteCoverageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	if req.RouteID == uuid.Nil {
		apierror.BadRequest(w, "route_id is required", []apierror.FieldError{
			{Field: "route_id", Rule: "required", Message: "route_id is required"},
		})
		return
	}

	effectiveFrom, ok := parseISODate(w, "effective_from", req.EffectiveFrom)
	if !ok {
		return
	}

	out, err := h.attachRouteUC.Execute(r.Context(), application.AttachRouteInput{
		TenantID:      tenantID,
		ContractID:    contractID,
		RouteID:       req.RouteID,
		CreatedBy:     userID,
		EffectiveFrom: effectiveFrom,
		UnitValue:     req.UnitValue,
		GlobalValue:   req.GlobalValue,
		Notes:         req.Notes,
	})
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	canSee, err := h.revenueContractValuesVisible(r.Context())
	if err != nil {
		apierror.InternalServerError(w)
		return
	}

	body := map[string]any{
		"version":  serializeVersion(out.Version, canSee),
		"coverage": serializeCoverage(out.Coverage),
	}
	apierror.JSONData(w, http.StatusCreated, body)
}

func (h *ClientHandler) detachRouteCoverage(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID := middleware.UserIDFromContext(r.Context())
	contractID, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	routeID, ok := parseUUID(w, chi.URLParam(r, "routeId"))
	if !ok {
		return
	}

	var req detachRouteCoverageRequest
	_ = json.NewDecoder(r.Body).Decode(&req) // body is optional on DELETE

	effectiveFromStr := strings.TrimSpace(req.EffectiveFrom)
	if effectiveFromStr == "" {
		effectiveFromStr = r.URL.Query().Get("effective_from")
	}
	effectiveFrom, ok := parseISODate(w, "effective_from", effectiveFromStr)
	if !ok {
		return
	}

	out, err := h.detachRouteUC.Execute(r.Context(), application.DetachRouteInput{
		TenantID:      tenantID,
		ContractID:    contractID,
		RouteID:       routeID,
		CreatedBy:     userID,
		EffectiveFrom: effectiveFrom,
		UnitValue:     req.UnitValue,
		GlobalValue:   req.GlobalValue,
		Notes:         req.Notes,
	})
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	canSee, err := h.revenueContractValuesVisible(r.Context())
	if err != nil {
		apierror.InternalServerError(w)
		return
	}
	apierror.JSONData(w, http.StatusOK, serializeVersion(out.Version, canSee))
}

// ─── Route helper ───────────────────────────────────────────────────────────

func (h *ClientHandler) getRouteRevenueContract(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	routeID, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	cov, err := h.routeContractUC.Execute(r.Context(), tenantID, routeID)
	if err != nil {
		h.handleDomainError(w, err)
		return
	}
	if cov == nil {
		apierror.NotFound(w, "route has no active revenue contract")
		return
	}
	apierror.JSONData(w, http.StatusOK, serializeCoverage(cov))
}

// ─── Helpers ─────────────────────────────────────────────────────────────────

// hydrateContractsForList serialises contract headers with latest_version only
// (one batch query). Coverage is omitted — list UIs do not need it.
func (h *ClientHandler) hydrateContractsForList(ctx context.Context, tenantID uuid.UUID, contracts []domain.RevenueContract, canSee bool) []revenueContractResponse {
	if len(contracts) == 0 {
		return []revenueContractResponse{}
	}

	ids := make([]uuid.UUID, len(contracts))
	for i := range contracts {
		ids[i] = contracts[i].ID
	}

	latestByContract, _ := h.getLatestVersionsBatchFn(ctx, tenantID, ids)

	out := make([]revenueContractResponse, 0, len(contracts))
	for i := range contracts {
		resp := serializeContract(&contracts[i])
		if v := latestByContract[contracts[i].ID]; v != nil {
			vv := serializeVersion(v, canSee)
			resp.LatestVersion = &vv
		}
		out = append(out, resp)
	}
	return out
}

// hydrateContract fills LatestVersion and Coverage for a single contract (detail GET).
func (h *ClientHandler) hydrateContract(ctx context.Context, tenantID uuid.UUID, rc *domain.RevenueContract, canSee bool) revenueContractResponse {
	resp := serializeContract(rc)
	if v, err := h.getLatestVersionFn(ctx, tenantID, rc.ID); err == nil && v != nil {
		vv := serializeVersion(v, canSee)
		resp.LatestVersion = &vv
	}
	if coverages, err := h.listCoverageUC.Execute(ctx, application.ListContractCoverageInput{
		TenantID: tenantID, ContractID: rc.ID, IncludeHistory: false,
	}); err == nil && len(coverages) > 0 {
		resp.Coverage = make([]routeCoverageResponse, 0, len(coverages))
		for i := range coverages {
			resp.Coverage = append(resp.Coverage, serializeCoverage(&coverages[i]))
		}
	}
	return resp
}

func (h *ClientHandler) publishedRoutesCount(ctx context.Context, tenantID, clientID uuid.UUID) int {
	n, err := h.clientRepo.CountPublishedRoutesForClient(ctx, tenantID, clientID)
	if err != nil {
		return 0
	}
	return n
}

func (h *ClientHandler) revenueContractValuesVisible(ctx context.Context) (bool, error) {
	role := middleware.UserRoleFromContext(ctx)
	return h.permCache.HasPermission(ctx, role, permRevenueContractValuesRead)
}

func parseUUID(w http.ResponseWriter, s string) (uuid.UUID, bool) {
	id, err := uuid.Parse(s)
	if err != nil {
		apierror.BadRequest(w, "invalid UUID in path", nil)
		return uuid.UUID{}, false
	}
	return id, true
}

func parseISODate(w http.ResponseWriter, field, raw string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(raw))
	if err != nil {
		apierror.BadRequest(w, field+" must be in YYYY-MM-DD format", []apierror.FieldError{
			{Field: field, Rule: "format", Message: field + " must be in YYYY-MM-DD format"},
		})
		return time.Time{}, false
	}
	return t.UTC(), true
}

// ─── Error mapping ──────────────────────────────────────────────────────────

func (h *ClientHandler) handleDomainError(w http.ResponseWriter, err error) {
	var nfe *domain.ClientNotFoundError
	if errors.As(err, &nfe) {
		apierror.NotFound(w, nfe.Error())
		return
	}

	var cnfe *domain.RevenueContractNotFoundError
	if errors.As(err, &cnfe) {
		apierror.NotFound(w, cnfe.Error())
		return
	}

	var rnc *domain.RouteNotCoveredByContractError
	if errors.As(err, &rnc) {
		apierror.NotFoundWithCode(w, "ROUTE_NOT_COVERED_BY_CONTRACT", rnc.Error())
		return
	}

	var dup *domain.DuplicateClientDocumentError
	if errors.As(err, &dup) {
		apierror.ConflictWithCode(w, "DUPLICATE_CLIENT_DOCUMENT", dup.Error())
		return
	}

	var dupSlug *domain.DuplicateClientSlugError
	if errors.As(err, &dupSlug) {
		apierror.ConflictWithCode(w, "DUPLICATE_CLIENT_SLUG", dupSlug.Error())
		return
	}

	var dupCode *domain.DuplicateContractCodeError
	if errors.As(err, &dupCode) {
		apierror.UnprocessableEntityWithCode(w, "DUPLICATE_CONTRACT_CODE", dupCode.Error(), nil)
		return
	}

	var icv *domain.InvalidContractValuesError
	if errors.As(err, &icv) {
		apierror.UnprocessableEntityWithCode(w, "INVALID_CONTRACT_VALUES", icv.Error(), nil)
		return
	}

	var mns *domain.ModalityNotSupportedError
	if errors.As(err, &mns) {
		apierror.UnprocessableEntityWithCode(w, "MODALITY_NOT_SUPPORTED", mns.Error(), nil)
		return
	}

	var cie *domain.ContractImmutableError
	if errors.As(err, &cie) {
		apierror.UnprocessableEntityWithCode(w, "CONTRACT_IMMUTABLE", cie.Error(), nil)
		return
	}

	var rac *domain.RouteAlreadyCoveredError
	if errors.As(err, &rac) {
		apierror.UnprocessableEntityWithCode(w, "ROUTE_ALREADY_COVERED", rac.Error(), nil)
		return
	}

	var aef *domain.AddendumEffectiveFromInvalidError
	if errors.As(err, &aef) {
		apierror.UnprocessableEntityWithCode(w, "ADDENDUM_EFFECTIVE_FROM_INVALID", aef.Error(), nil)
		return
	}

	var avr *domain.AddendumValueRequiredError
	if errors.As(err, &avr) {
		apierror.UnprocessableEntityWithCode(w, "ADDENDUM_VALUE_REQUIRED", avr.Error(), nil)
		return
	}

	var acts *domain.AddendumChangeTypeScopeError
	if errors.As(err, &acts) {
		apierror.UnprocessableEntityWithCode(w, "ADDENDUM_CHANGE_TYPE_SCOPE", acts.Error(), nil)
		return
	}

	var cat *domain.ContractAlreadyTerminatedError
	if errors.As(err, &cat) {
		apierror.UnprocessableEntityWithCode(w, "CONTRACT_ALREADY_TERMINATED", cat.Error(), nil)
		return
	}

	var inv *domain.InvalidCNPJError
	if errors.As(err, &inv) {
		apierror.BadRequest(w, inv.Error(), nil)
		return
	}

	var ve *domain.ValidationError
	if errors.As(err, &ve) {
		apierror.BadRequest(w, ve.Message, []apierror.FieldError{
			{Field: ve.Field, Rule: ve.Rule, Message: ve.Message},
		})
		return
	}

	var cti *domain.ClientTenantInvalidError
	if errors.As(err, &cti) {
		apierror.BadRequest(w, cti.Error(), nil)
		return
	}

	var cil *domain.ClientInactiveCadastroLockedError
	if errors.As(err, &cil) {
		apierror.UnprocessableEntityWithCode(w, "CLIENT_INACTIVE_CADASTRO_LOCKED", cil.Error(), nil)
		return
	}

	apierror.Handle(w, err)
}
