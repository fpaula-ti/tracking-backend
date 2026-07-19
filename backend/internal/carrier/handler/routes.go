package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

// Routes mounts carrier endpoints with per-route RBAC.
func (h *CarrierHandler) Routes() http.Handler {
	r := chi.NewRouter()

	pRead := middleware.RequirePermission("carrier.read", h.permCache)
	pWrite := middleware.RequirePermission("carrier.write", h.permCache)

	r.With(pRead).Get("/", h.list)
	r.With(pWrite).Post("/", h.create)
	r.With(pRead).Get("/{id}", h.get)
	r.With(pWrite).Put("/{id}", h.update)
	r.With(pWrite).Patch("/{id}/status", h.patchStatus)

	r.Delete("/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusMethodNotAllowed)
	})

	return r
}
