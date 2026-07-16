package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/route/application"
)

type assignPassengersBody struct {
	PassengerIDs []string `json:"passenger_ids"`
}

func (h *RouteHandler) assignPassengers(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	rid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		apierror.BadRequest(w, "invalid route id", nil)
		return
	}
	var body assignPassengersBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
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
	if err := h.assignPassengersUC.Execute(r.Context(), application.AssignPassengersInput{
		TenantID:     tenantID,
		RouteID:      rid,
		PassengerIDs: pids,
	}); err != nil {
		h.handleErr(w, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}
