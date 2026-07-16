package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

// Routes mounts route endpoints with per-route RBAC (módulo 08).
func (h *RouteHandler) Routes() http.Handler {
	r := chi.NewRouter()

	pRead := middleware.RequirePermission("route.read", h.permCache)
	pCreate := middleware.RequirePermission("route.create", h.permCache)
	pUpdate := middleware.RequirePermission("route.update", h.permCache)
	pDeactivate := middleware.RequirePermission("route.deactivate", h.permCache)
	pPublish := middleware.RequirePermission("route.publish", h.permCache)
	pGenerate := middleware.RequirePermission("route.generate", h.permCache)
	pApproveProposal := middleware.RequirePermission("route.approve_proposal", h.permCache)
	pRejectProposal := middleware.RequirePermission("route.reject_proposal", h.permCache)
	pReorderStops := middleware.RequirePermission("route.reorder_stops", h.permCache)

	r.With(pRead).Get("/", h.list)
	r.With(pCreate).Post("/", h.create)

	r.With(pGenerate).Post("/generate", h.generateRoutes)
	r.With(pGenerate).Post("/{id}/assign-passengers", h.assignPassengers)
	r.With(pApproveProposal).Post("/bulk-approve-proposals", h.bulkApproveRouteProposals)
	r.With(pRejectProposal).Post("/bulk-reject-proposals", h.bulkRejectRouteProposals)
	r.With(pRead).Get("/{id}", h.get)
	r.With(pUpdate).Put("/{id}", h.replace)
	r.With(pUpdate, pDeactivate).Patch("/{id}", h.patch)
	r.With(pUpdate).Post("/{id}/calculate-geometry", h.calculateGeometry)
	r.With(pPublish).Post("/{id}/approve-duration-override", h.approveDurationOverride)
	r.With(pPublish).Post("/{id}/publish", h.publish)

	r.With(pApproveProposal).Post("/{id}/approve-proposal", h.approveRouteProposal)
	r.With(pRejectProposal).Post("/{id}/reject-proposal", h.rejectRouteProposal)
	r.With(pReorderStops).Post("/{id}/reorder-stops", h.reorderRouteStops)

	r.Delete("/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusMethodNotAllowed)
	})

	return r
}
