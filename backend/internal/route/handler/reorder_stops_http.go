package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

type reorderStopsBody struct {
	PickupPointIDs []string `json:"pickup_point_ids"`
}

// reorderRouteStops changes only the sequence of stops on an operational route.
func (h *RouteHandler) reorderRouteStops(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	routeID, ok := parseUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	var body reorderStopsBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	ids := make([]uuid.UUID, 0, len(body.PickupPointIDs))
	for _, value := range body.PickupPointIDs {
		id, err := uuid.Parse(strings.TrimSpace(value))
		if err != nil {
			apierror.BadRequest(w, "invalid pickup_point_ids entry", nil)
			return
		}
		ids = append(ids, id)
	}
	route, err := h.reorderStopsUC.Execute(r.Context(), tenantID, routeID, ids)
	if err != nil {
		h.handleErr(w, err)
		return
	}
	apierror.JSONData(w, http.StatusOK, routeDetailFromRouteOnly(route))
}

func routeDetailFromRouteOnly(route *domain.Route) map[string]any {
	// The use case returns the route aggregate. Keep the response shape consistent
	// with the route detail endpoint without introducing a proposal representation.
	return routeCoreJSON(route)
}
