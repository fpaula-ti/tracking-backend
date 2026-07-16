package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	simapp "github.com/FlavioVilaca/tracking/internal/simulation/application"
	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

type dataEnvelope struct {
	Data struct {
		Type       string          `json:"type"`
		Attributes json.RawMessage `json:"attributes"`
	} `json:"data"`
}

type createAttrs struct {
	ClientID       string          `json:"client_id"`
	Name           string          `json:"name"`
	Description    string          `json:"description"`
	SimulationType string          `json:"simulation_type"`
	InputRouteIDs  []string        `json:"input_route_ids"`
	Parameters     json.RawMessage `json:"parameters"`
}

type patchAttrs struct {
	Name                 *string `json:"name"`
	Description          *string `json:"description"`
	Status               *string `json:"status"`
	RejectionReason      *string `json:"rejection_reason"`
	DiscardReason        *string `json:"discard_reason"`
	FactoryApprovalNotes *string `json:"factory_approval_notes"`
	ScheduledImplementOn *string `json:"scheduled_implement_on"`
}

func (h *Handler) postSimulation(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.createUC == nil {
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
	if body.Data.Type != routeSimulationType {
		apierror.BadRequest(w, "data.type must be route_simulation", nil)
		return
	}
	var attrs createAttrs
	if err := json.Unmarshal(body.Data.Attributes, &attrs); err != nil {
		apierror.BadRequest(w, "invalid attributes", nil)
		return
	}
	clientID, err := uuid.Parse(attrs.ClientID)
	if err != nil {
		apierror.BadRequest(w, "invalid client_id", nil)
		return
	}
	routeIDs, err := parseUUIDList(attrs.InputRouteIDs)
	if err != nil {
		apierror.BadRequest(w, "invalid input_route_ids", nil)
		return
	}

	sim, err := h.createUC.Execute(r.Context(), simapp.CreateSimulationInput{
		TenantID:       tenantID,
		ClientID:       clientID,
		Name:           attrs.Name,
		Description:    attrs.Description,
		SimulationType: domain.SimulationType(attrs.SimulationType),
		InputRouteIDs:  routeIDs,
		Parameters:     attrs.Parameters,
		CreatedBy:      userID,
	})
	if err != nil {
		h.handleSimulationErr(w, err)
		return
	}
	writeSimulation(w, http.StatusAccepted, *sim)
}

func (h *Handler) listSimulations(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.listUC == nil {
		apierror.InternalServerError(w)
		return
	}
	tenantID := middleware.TenantIDFromContext(r.Context())
	page, perPage := parsePageQuery(r)
	clientID, err := parseOptionalUUID(r.URL.Query().Get("client_id"))
	if err != nil {
		apierror.BadRequest(w, "invalid client_id", nil)
		return
	}
	var status *domain.Status
	if st := r.URL.Query().Get("status"); st != "" {
		s := domain.Status(st)
		status = &s
	}
	out, err := h.listUC.Execute(r.Context(), simapp.ListSimulationsInput{
		TenantID: tenantID,
		Filter: domain.SimulationFilter{
			ClientID: clientID,
			Status:   status,
			Limit:    perPage,
			Offset:   (page - 1) * perPage,
		},
	})
	if err != nil {
		h.handleSimulationErr(w, err)
		return
	}
	items := make([]map[string]any, len(out.Items))
	for i, sim := range out.Items {
		items[i] = simulationToAttrs(sim)
	}
	apierror.JSONData(w, http.StatusOK, map[string]any{
		"type": routeSimulationType,
		"attributes": map[string]any{
			"items":    items,
			"total":    out.Total,
			"page":     page,
			"per_page": perPage,
		},
	})
}

func (h *Handler) getSimulation(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.getUC == nil {
		apierror.InternalServerError(w)
		return
	}
	tenantID := middleware.TenantIDFromContext(r.Context())
	simID, err := uuid.Parse(chi.URLParam(r, "simulationId"))
	if err != nil {
		apierror.BadRequest(w, "invalid simulation id", nil)
		return
	}
	detail, err := h.getUC.Execute(r.Context(), tenantID, simID)
	if err != nil {
		h.handleSimulationErr(w, err)
		return
	}
	writeSimulationDetail(w, detail)
}

func (h *Handler) patchSimulation(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.patchUC == nil {
		apierror.InternalServerError(w)
		return
	}
	tenantID := middleware.TenantIDFromContext(r.Context())
	simID, err := uuid.Parse(chi.URLParam(r, "simulationId"))
	if err != nil {
		apierror.BadRequest(w, "invalid simulation id", nil)
		return
	}
	var body dataEnvelope
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	if body.Data.Type != routeSimulationType {
		apierror.BadRequest(w, "data.type must be route_simulation", nil)
		return
	}
	var attrs patchAttrs
	if err := json.Unmarshal(body.Data.Attributes, &attrs); err != nil {
		apierror.BadRequest(w, "invalid attributes", nil)
		return
	}
	if attrs.Status == nil {
		apierror.BadRequest(w, "status is required", nil)
		return
	}
	if domain.Status(*attrs.Status) == domain.StatusImplemented {
		apierror.ConflictWithCode(w, "INVALID_TRANSITION", "implemented is system-only")
		return
	}
	var scheduled *time.Time
	if attrs.ScheduledImplementOn != nil && *attrs.ScheduledImplementOn != "" {
		d, err := time.Parse("2006-01-02", *attrs.ScheduledImplementOn)
		if err != nil {
			apierror.BadRequest(w, "scheduled_implement_on must be YYYY-MM-DD", nil)
			return
		}
		scheduled = &d
	}
	sim, err := h.patchUC.Execute(r.Context(), simapp.PatchSimulationInput{
		TenantID:             tenantID,
		SimulationID:         simID,
		ToStatus:             domain.Status(*attrs.Status),
		RejectionReason:      attrs.RejectionReason,
		DiscardReason:        attrs.DiscardReason,
		FactoryApprovalNotes: attrs.FactoryApprovalNotes,
		ScheduledImplementOn: scheduled,
	})
	if err != nil {
		h.handleSimulationErr(w, err)
		return
	}
	writeSimulation(w, http.StatusOK, *sim)
}

func (h *Handler) postPDF(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.pdfUC == nil {
		apierror.InternalServerError(w)
		return
	}
	tenantID := middleware.TenantIDFromContext(r.Context())
	simID, err := uuid.Parse(chi.URLParam(r, "simulationId"))
	if err != nil {
		apierror.BadRequest(w, "invalid simulation id", nil)
		return
	}
	out, err := h.pdfUC.Execute(r.Context(), tenantID, simID)
	if err != nil {
		h.handleSimulationErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, map[string]any{
		"type": routeSimulationType,
		"attributes": map[string]any{
			"internal_pdf_url": out.InternalPDFURL,
			"factory_pdf_url":  out.FactoryPDFURL,
		},
	})
}

func (h *Handler) runImplementation(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.implementUC == nil {
		apierror.InternalServerError(w)
		return
	}
	if err := h.implementUC.RunOnce(r.Context(), time.Now().UTC()); err != nil {
		h.handleSimulationErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, map[string]any{
		"type": "simulation_implementation_run",
		"attributes": map[string]any{
			"processed_at": time.Now().UTC().Format(time.RFC3339),
		},
	})
}

func parseUUIDList(raw []string) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, len(raw))
	for i, s := range raw {
		id, err := uuid.Parse(s)
		if err != nil {
			return nil, err
		}
		out[i] = id
	}
	return out, nil
}
