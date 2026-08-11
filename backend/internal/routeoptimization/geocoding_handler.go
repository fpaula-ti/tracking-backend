package routeoptimization

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/go-chi/chi/v5"
)

type GeocodingHandler struct {
	photon *PhotonClient
	perm   middleware.PermissionCache
}

func NewGeocodingHandler(photon *PhotonClient, perm middleware.PermissionCache) *GeocodingHandler {
	return &GeocodingHandler{photon: photon, perm: perm}
}
func (h *GeocodingHandler) GeocodingRoutes() http.Handler {
	r := chi.NewRouter()
	p := middleware.RequirePermission("tenant.read", h.perm)
	r.With(p).Get("/search", h.search)
	r.With(p).Get("/reverse", h.reverse)
	return r
}
func (h *GeocodingHandler) search(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) < 2 {
		apierror.BadRequest(w, "q must contain at least two characters", nil)
		return
	}
	body, err := h.photon.Search(r.Context(), q)
	if err != nil {
		apierror.ServiceUnavailableWithCode(w, "GEOCODER_UNAVAILABLE", "private geocoder is unavailable")
		return
	}
	apierror.JSON(w, http.StatusOK, map[string]any{"data": body})
}
func (h *GeocodingHandler) reverse(w http.ResponseWriter, r *http.Request) {
	lat, err := strconv.ParseFloat(r.URL.Query().Get("lat"), 64)
	if err != nil || lat < -90 || lat > 90 {
		apierror.BadRequest(w, "invalid lat", nil)
		return
	}
	lng, err := strconv.ParseFloat(r.URL.Query().Get("lng"), 64)
	if err != nil || lng < -180 || lng > 180 {
		apierror.BadRequest(w, "invalid lng", nil)
		return
	}
	body, err := h.photon.Reverse(r.Context(), lat, lng)
	if err != nil {
		apierror.ServiceUnavailableWithCode(w, "GEOCODER_UNAVAILABLE", "private geocoder is unavailable")
		return
	}
	apierror.JSON(w, http.StatusOK, map[string]any{"data": body})
}
