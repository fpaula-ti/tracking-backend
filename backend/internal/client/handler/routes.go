package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

// Routes mounts /api/v1/clients with per-route RBAC (M03 contracts/module-03-client.yaml).
func (h *ClientHandler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(h.requireTenantBinding)

	pRead := middleware.RequirePermission("client.read", h.permCache)
	pManage := middleware.RequirePermission("client.manage", h.permCache)

	r.With(pRead).Get("/", h.listClients)
	r.With(pManage).Post("/", h.createClient)
	r.With(pRead).Get("/{id}", h.getClient)
	r.With(pManage).Put("/{id}", h.updateClient)
	r.With(pManage).Patch("/{id}/status", h.patchClientStatus)

	r.With(middleware.RequirePermission("revenue.manage", h.permCache)).
		Post("/{id}/revenue-contracts", h.createRevenueContract)
	r.With(middleware.RequirePermission("client.read", h.permCache)).
		Get("/{id}/revenue-contracts", h.listRevenueContracts)
	r.With(middleware.RequirePermission("revenue.manage", h.permCache)).
		Get("/{id}/revenue-contracts/suggest-code", h.suggestContractCode)

	// RN-03.10: no physical delete on clients
	r.Delete("/{id}", func(w http.ResponseWriter, r *http.Request) {
		apierror.MethodNotAllowed(w, "DELETE is not allowed for clients")
	})

	return r
}
