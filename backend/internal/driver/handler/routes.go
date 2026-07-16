package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

// Routes mounts driver endpoints with per-route RBAC.
func (h *DriverHandler) Routes() http.Handler {
	r := chi.NewRouter()

	pRead := middleware.RequirePermission("driver.read", h.permCache)
	pCreate := middleware.RequirePermission("driver.create", h.permCache)
	pUpdate := middleware.RequirePermission("driver.update", h.permCache)
	pManage := middleware.RequirePermission("driver.manage", h.permCache)

	r.With(pRead).Get("/", h.list)
	r.With(pCreate).Post("/", h.create)
	r.With(pRead).Get("/{id}", h.get)
	r.With(pUpdate).Put("/{id}", h.update)
	r.With(pManage).Patch("/{id}", h.patchStatus)
	r.With(pManage).Post("/{id}/reset-password", h.resetPassword)
	r.With(pManage).Post("/{id}/regenerate-code", h.regenerateCode)

	r.Delete("/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusMethodNotAllowed)
	})

	return r
}
