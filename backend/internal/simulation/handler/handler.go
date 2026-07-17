package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	simapp "github.com/FlavioVilaca/tracking/internal/simulation/application"
	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

const routeSimulationType = "route_simulation"

// Handler exposes `/simulations/*` (module 14).
type Handler struct {
	createUC      *simapp.CreateSimulationUseCase
	getUC         *simapp.GetSimulationUseCase
	listUC        *simapp.ListSimulationsUseCase
	patchUC       *simapp.PatchSimulationUseCase
	pdfUC         *simapp.GenerateProposalPDFUseCase
	implementUC   *simapp.ImplementDueSimulationsUseCase
	perm          middleware.PermissionCache
}

func New(
	createUC *simapp.CreateSimulationUseCase,
	getUC *simapp.GetSimulationUseCase,
	listUC *simapp.ListSimulationsUseCase,
	patchUC *simapp.PatchSimulationUseCase,
	pdfUC *simapp.GenerateProposalPDFUseCase,
	implementUC *simapp.ImplementDueSimulationsUseCase,
	perm middleware.PermissionCache,
) *Handler {
	return &Handler{
		createUC: createUC, getUC: getUC, listUC: listUC, patchUC: patchUC,
		pdfUC: pdfUC, implementUC: implementUC, perm: perm,
	}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.With(middleware.RequirePermission("simulation.request", h.perm)).Post("/", h.postSimulation)
	r.With(middleware.RequirePermission("simulation.request", h.perm)).Get("/", h.listSimulations)
	r.With(middleware.RequirePermission("simulation.request", h.perm)).Get("/{simulationId}", h.getSimulation)
	r.With(middleware.RequirePermission("simulation.request", h.perm)).Patch("/{simulationId}", h.patchSimulation)
	r.With(middleware.RequirePermission("simulation.request", h.perm)).Post("/{simulationId}/pdf", h.postPDF)
	return r
}

func (h *Handler) InternalRoutes() http.Handler {
	r := chi.NewRouter()
	r.With(middleware.RequirePermission("simulation.request", h.perm)).Post("/run-implementation", h.runImplementation)
	return r
}

func (h *Handler) handleSimulationErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrSimulationNotFound):
		apierror.NotFound(w, "simulation not found")
	case errors.Is(err, domain.ErrSimulationResultNotFound):
		apierror.NotFound(w, "simulation result not found")
	case errors.Is(err, domain.ErrInvalidTransition):
		apierror.ConflictWithCode(w, "INVALID_TRANSITION", err.Error())
	case errors.Is(err, domain.ErrRouteNotFoundForSimulation):
		apierror.UnprocessableEntityWithCode(w, "ROUTE_NOT_FOUND", err.Error(), nil)
	case errors.Is(err, domain.ErrCapacityExceeded):
		apierror.UnprocessableEntityWithCode(w, "CAPACITY_EXCEEDED", err.Error(), nil)
	case errors.Is(err, domain.ErrDiscardReasonRequired),
		errors.Is(err, domain.ErrRejectionReasonRequired),
		errors.Is(err, domain.ErrScheduledDateRequired),
		errors.Is(err, domain.ErrPDFRequired),
		errors.Is(err, domain.ErrInvalidSimulationName),
		errors.Is(err, domain.ErrEmptyInputRoutes),
		errors.Is(err, domain.ErrInvalidSimulationType):
		apierror.BadRequest(w, err.Error(), nil)
	default:
		apierror.Handle(w, err)
	}
}

func parsePageQuery(r *http.Request) (page, perPage int) {
	page = 1
	perPage = 25
	if v := r.URL.Query().Get("page"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			page = n
		}
	}
	if v := r.URL.Query().Get("per_page"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 100 {
			perPage = n
		}
	}
	return page, perPage
}

func parseOptionalUUID(raw string) (*uuid.UUID, error) {
	if raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func writeSimulation(w http.ResponseWriter, status int, sim domain.RouteSimulation) {
	apierror.JSONData(w, status, map[string]any{
		"type":       routeSimulationType,
		"attributes": simulationToAttrs(sim),
	})
}

func writeSimulationDetail(w http.ResponseWriter, detail *simapp.SimulationDetail) {
	attrs := simulationToAttrs(detail.Simulation)
	if detail.Result != nil {
		attrs["result"] = resultToAttrs(*detail.Result, detail.StaleEntitiesDetected)
	}
	apierror.JSONData(w, http.StatusOK, map[string]any{
		"type":       routeSimulationType,
		"attributes": attrs,
	})
}

func simulationToAttrs(sim domain.RouteSimulation) map[string]any {
	attrs := map[string]any{
		"id":                sim.ID.String(),
		"tenant_id":         sim.TenantID.String(),
		"name":              sim.Name,
		"description":       sim.Description,
		"simulation_type":   string(sim.SimulationType),
		"input_route_ids":   uuidSliceToStrings(sim.InputRouteIDs),
		"parameters":        json.RawMessage(sim.Parameters),
		"status":            string(sim.Status),
		"algorithm_version": sim.AlgorithmVersion,
		"created_by":        sim.CreatedBy.String(),
		"created_at":        sim.CreatedAt.UTC().Format(time.RFC3339),
		"updated_at":        sim.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if sim.ScheduledImplementOn != nil {
		attrs["scheduled_implement_on"] = sim.ScheduledImplementOn.UTC().Format("2006-01-02")
	}
	if sim.RejectionReason != nil {
		attrs["rejection_reason"] = *sim.RejectionReason
	}
	if sim.DiscardReason != nil {
		attrs["discard_reason"] = *sim.DiscardReason
	}
	if sim.FactoryApprovalNotes != nil {
		attrs["factory_approval_notes"] = *sim.FactoryApprovalNotes
	}
	return attrs
}

func resultToAttrs(res domain.SimulationResult, stale bool) map[string]any {
	attrs := map[string]any{
		"proposed_routes":        res.ProposedRoutes,
		"disclaimers":            res.Disclaimers,
		"stale_data_warning":     stale,
	}
	if res.KmBefore != nil {
		attrs["km_before"] = *res.KmBefore
	}
	if res.KmAfter != nil {
		attrs["km_after"] = *res.KmAfter
	}
	if res.KmBefore != nil && res.KmAfter != nil {
		attrs["delta_km"] = *res.KmBefore - *res.KmAfter
	}
	if res.EstimatedLitersBefore != nil {
		attrs["estimated_liters_before"] = *res.EstimatedLitersBefore
	}
	if res.EstimatedLitersAfter != nil {
		attrs["estimated_liters_after"] = *res.EstimatedLitersAfter
	}
	if res.EstimatedLitersSaved != nil {
		attrs["estimated_liters_saved"] = *res.EstimatedLitersSaved
	}
	if res.ConfidenceIntervalPct != nil {
		attrs["confidence_interval_pct"] = *res.ConfidenceIntervalPct
	}
	if res.ProposalPDFInternalS3Key != nil {
		attrs["proposal_pdf_internal_s3_key"] = *res.ProposalPDFInternalS3Key
	}
	if res.ProposalPDFFactoryS3Key != nil {
		attrs["proposal_pdf_factory_s3_key"] = *res.ProposalPDFFactoryS3Key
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
