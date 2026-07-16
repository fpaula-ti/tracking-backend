package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

// Routes mounts vehicle endpoints with per-route RBAC (Etapa 6 — docs/arquitetura/09-padroes-engenharia.md §3).
func (h *VehicleHandler) Routes() http.Handler {
	r := chi.NewRouter()

	pRead := middleware.RequirePermission("vehicle.read", h.permCache)
	pCostRead := middleware.RequirePermission("cost.read", h.permCache)
	pCreate := middleware.RequirePermission("vehicle.create", h.permCache)
	pUpdate := middleware.RequirePermission("vehicle.update", h.permCache)
	pManage := middleware.RequirePermission("vehicle.manage", h.permCache)

	r.With(pRead).Get("/", h.list)
	r.With(pCreate).Post("/", h.create)
	r.With(pRead).Get("/{id}", h.get)
	r.With(pUpdate).Put("/{id}", h.update)
	r.With(pManage).Patch("/{id}/status", h.patchStatus)
	r.With(pRead).Get("/{id}/status-history", h.listStatusHistory)
	r.With(pRead, pCostRead).Get("/{id}/timeline", h.getTimeline)

	r.Delete("/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusMethodNotAllowed)
	})

	return r
}
