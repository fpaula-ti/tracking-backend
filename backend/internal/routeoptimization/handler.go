package routeoptimization

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

type Handler struct {
	repo *Repository
	perm middleware.PermissionCache
}

func NewHandler(repo *Repository, perm middleware.PermissionCache) *Handler {
	return &Handler{repo: repo, perm: perm}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.With(middleware.RequirePermission("route.optimization.request", h.perm)).Post("/", h.create)
	r.With(middleware.RequirePermission("route.optimization.read", h.perm)).Get("/", h.list)
	r.With(middleware.RequirePermission("route.optimization.read", h.perm)).Get("/{studyID}", h.get)
	// Approval is intentionally a separate, privileged operation. Draft materialization
	// will only be enabled after every proposed route has an operational driver.
	r.With(middleware.RequirePermission("route.optimization.approve", h.perm)).Post("/{studyID}/approve", h.approve)
	return r
}

type createStudyBody struct {
	Name            string `json:"name"`
	ArrivalDeadline string `json:"arrival_deadline"`
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var body createStudyBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.BadRequest(w, "invalid JSON body", nil)
		return
	}
	if strings.TrimSpace(body.Name) == "" || strings.TrimSpace(body.ArrivalDeadline) == "" {
		apierror.BadRequest(w, "name and arrival_deadline are required", nil)
		return
	}
	study, err := h.repo.CreateStudy(r.Context(), middleware.TenantIDFromContext(r.Context()), middleware.UserIDFromContext(r.Context()), strings.TrimSpace(body.Name), strings.TrimSpace(body.ArrivalDeadline))
	if err != nil {
		apierror.InternalServerError(w)
		return
	}
	apierror.JSONData(w, http.StatusAccepted, study)
}
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := h.repo.ListStudies(r.Context(), middleware.TenantIDFromContext(r.Context()), limit)
	if err != nil {
		apierror.InternalServerError(w)
		return
	}
	apierror.JSON(w, http.StatusOK, map[string]any{"data": items})
}
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "studyID"))
	if err != nil {
		apierror.BadRequest(w, "invalid study id", nil)
		return
	}
	study, err := h.repo.GetStudyDetail(r.Context(), middleware.TenantIDFromContext(r.Context()), id)
	if err == pgx.ErrNoRows {
		apierror.NotFound(w, "route optimization study not found")
		return
	}
	if err != nil {
		apierror.InternalServerError(w)
		return
	}
	apierror.JSONData(w, http.StatusOK, study)
}
func (h *Handler) approve(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "studyID"))
	if err != nil {
		apierror.BadRequest(w, "invalid study id", nil)
		return
	}
	routes, err := h.repo.Approve(r.Context(), middleware.TenantIDFromContext(r.Context()), id, middleware.UserIDFromContext(r.Context()))
	if err != nil {
		apierror.UnprocessableEntityWithCode(w, "STUDY_NOT_APPROVABLE", err.Error(), nil)
		return
	}
	apierror.JSONData(w, http.StatusOK, map[string]any{"route_ids": routes})
}
