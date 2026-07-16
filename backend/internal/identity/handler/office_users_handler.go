package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/identity/application"
	"github.com/FlavioVilaca/tracking/internal/identity/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/platform/pagination"
)

// OfficeUsersHandler serves tenant-scoped office user admin APIs (list/detail/update/status/roles, role catalog).
type OfficeUsersHandler struct {
	listUC        *application.ListOfficeUsersUseCase
	getUC         *application.GetOfficeUserUseCase
	listRolesUC   *application.ListTenantRolesUseCase
	updateUC      *application.UpdateOfficeUserUseCase
	patchStatusUC *application.PatchOfficeUserStatusUseCase
	assignRoleUC  *application.AssignOfficeUserRoleUseCase
	removeRoleUC  *application.RemoveOfficeUserRoleUseCase
}

// NewOfficeUsersHandler wires office user admin use cases.
func NewOfficeUsersHandler(
	listUC *application.ListOfficeUsersUseCase,
	getUC *application.GetOfficeUserUseCase,
	listRolesUC *application.ListTenantRolesUseCase,
	updateUC *application.UpdateOfficeUserUseCase,
	patchStatusUC *application.PatchOfficeUserStatusUseCase,
	assignRoleUC *application.AssignOfficeUserRoleUseCase,
	removeRoleUC *application.RemoveOfficeUserRoleUseCase,
) *OfficeUsersHandler {
	return &OfficeUsersHandler{
		listUC:        listUC,
		getUC:         getUC,
		listRolesUC:   listRolesUC,
		updateUC:      updateUC,
		patchStatusUC: patchStatusUC,
		assignRoleUC:  assignRoleUC,
		removeRoleUC:  removeRoleUC,
	}
}

type officeUserResponse struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Email       string     `json:"email"`
	Phone       string     `json:"phone,omitempty"`
	Sector      string     `json:"sector,omitempty"`
	Status      string     `json:"status"`
	Roles       []string   `json:"roles"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

func toOfficeUserResponse(u *domain.OfficeUserWithRoles) officeUserResponse {
	var email string
	if u.Email != nil {
		email = *u.Email
	}
	var phone string
	if u.Phone != nil {
		phone = *u.Phone
	}
	var sector string
	if u.Sector != nil {
		sector = *u.Sector
	}
	return officeUserResponse{
		ID:          u.ID.String(),
		Name:        u.Name,
		Email:       email,
		Phone:       phone,
		Sector:      sector,
		Status:      string(u.Status),
		Roles:       u.RoleNames,
		LastLoginAt: u.LastLoginAt,
		CreatedAt:   u.CreatedAt,
	}
}

func (h *OfficeUsersHandler) resolveTenantID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	tenantID, ok := middleware.TenantIDFromContextOK(r.Context())
	if !ok {
		apierror.Forbidden(w, "tenant scope required")
		return uuid.Nil, false
	}
	return tenantID, true
}

func parseUserListPagination(r *http.Request) pagination.Params {
	p := pagination.ParseParams(r)
	if ps := strings.TrimSpace(r.URL.Query().Get("page_size")); ps != "" {
		v, err := strconv.Atoi(ps)
		if err == nil && v > 0 {
			p.PerPage = v
			if p.PerPage > pagination.MaxPerPage {
				p.PerPage = pagination.MaxPerPage
			}
		}
	}
	return p
}

// HandleList GET /users
func (h *OfficeUsersHandler) HandleList() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantID, ok := h.resolveTenantID(w, r)
		if !ok {
			return
		}
		p := parseUserListPagination(r)
		var roleF, statusF *string
		if v := strings.TrimSpace(r.URL.Query().Get("role")); v != "" {
			roleF = &v
		}
		if v := strings.TrimSpace(r.URL.Query().Get("status")); v != "" {
			statusF = &v
		}
		out, err := h.listUC.Execute(r.Context(), application.ListOfficeUsersInput{
			TenantID:     tenantID,
			RoleFilter:   roleF,
			StatusFilter: statusF,
			Page:         p.Page,
			PageSize:     p.PerPage,
		})
		if err != nil {
			slog.Error("list office users", "err", err)
			apierror.InternalServerError(w)
			return
		}
		items := make([]officeUserResponse, len(out.Items))
		for i := range out.Items {
			items[i] = toOfficeUserResponse(&out.Items[i])
		}
		resp := pagination.NewResult(items, out.TotalItems, p)
		apierror.JSON(w, http.StatusOK, resp)
	}
}

// HandleGet GET /users/{userId}
func (h *OfficeUsersHandler) HandleGet() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantID, ok := h.resolveTenantID(w, r)
		if !ok {
			return
		}
		userID, err := uuid.Parse(chi.URLParam(r, "userId"))
		if err != nil {
			apierror.BadRequest(w, "invalid user id", nil)
			return
		}
		u, err := h.getUC.Execute(r.Context(), tenantID, userID)
		if err != nil {
			h.mapOfficeUserErr(w, err)
			return
		}
		apierror.JSONData(w, http.StatusOK, toOfficeUserResponse(u))
	}
}

type updateOfficeUserRequest struct {
	Name   *string `json:"name"`
	Email  *string `json:"email"`
	Phone  *string `json:"phone"`
	Sector *string `json:"sector"`
}

// HandleUpdate PUT /users/{userId}
func (h *OfficeUsersHandler) HandleUpdate() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantID, ok := h.resolveTenantID(w, r)
		if !ok {
			return
		}
		userID, err := uuid.Parse(chi.URLParam(r, "userId"))
		if err != nil {
			apierror.BadRequest(w, "invalid user id", nil)
			return
		}
		current, err := h.getUC.Execute(r.Context(), tenantID, userID)
		if err != nil {
			h.mapOfficeUserErr(w, err)
			return
		}

		var req updateOfficeUserRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			apierror.BadRequest(w, "invalid request body", nil)
			return
		}

		if req.Name != nil {
			want := strings.TrimSpace(*req.Name)
			if want != "" && want != strings.TrimSpace(current.Name) {
				apierror.UnprocessableEntityWithCode(w, "NAME_IMMUTABLE", "name cannot be changed after user creation", nil)
				return
			}
		}

		out, err := h.updateUC.Execute(r.Context(), application.UpdateOfficeUserInput{
			TenantID: tenantID,
			UserID:   userID,
			Email:    req.Email,
			Phone:    req.Phone,
			Sector:   req.Sector,
		})
		if err != nil {
			h.mapOfficeUserMutationErr(w, err)
			return
		}
		apierror.JSONData(w, http.StatusOK, toOfficeUserResponse(out))
	}
}

type patchOfficeUserStatusRequest struct {
	Status string `json:"status"`
}

// HandlePatchStatus PATCH /users/{userId}/status
func (h *OfficeUsersHandler) HandlePatchStatus() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantID, ok := h.resolveTenantID(w, r)
		if !ok {
			return
		}
		userID, err := uuid.Parse(chi.URLParam(r, "userId"))
		if err != nil {
			apierror.BadRequest(w, "invalid user id", nil)
			return
		}
		var req patchOfficeUserStatusRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			apierror.BadRequest(w, "invalid request body", nil)
			return
		}
		st := domain.UserStatus(strings.TrimSpace(req.Status))
		out, err := h.patchStatusUC.Execute(r.Context(), application.PatchOfficeUserStatusInput{
			TenantID:  tenantID,
			UserID:    userID,
			NewStatus: st,
		})
		if err != nil {
			h.mapOfficeUserMutationErr(w, err)
			return
		}
		apierror.JSONData(w, http.StatusOK, toOfficeUserResponse(out))
	}
}

type assignRoleRequest struct {
	RoleName string `json:"role_name"`
}

// HandleAssignRole POST /users/{userId}/roles
func (h *OfficeUsersHandler) HandleAssignRole() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantID, ok := h.resolveTenantID(w, r)
		if !ok {
			return
		}
		userID, err := uuid.Parse(chi.URLParam(r, "userId"))
		if err != nil {
			apierror.BadRequest(w, "invalid user id", nil)
			return
		}
		var req assignRoleRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			apierror.BadRequest(w, "invalid request body", nil)
			return
		}
		if err := h.assignRoleUC.Execute(r.Context(), application.AssignOfficeUserRoleInput{
			TenantID: tenantID,
			UserID:   userID,
			RoleName: req.RoleName,
		}); err != nil {
			h.mapOfficeUserMutationErr(w, err)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}
}

// HandleRemoveRole DELETE /users/{userId}/roles/{roleName}
func (h *OfficeUsersHandler) HandleRemoveRole() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantID, ok := h.resolveTenantID(w, r)
		if !ok {
			return
		}
		userID, err := uuid.Parse(chi.URLParam(r, "userId"))
		if err != nil {
			apierror.BadRequest(w, "invalid user id", nil)
			return
		}
		roleName := strings.TrimSpace(chi.URLParam(r, "roleName"))
		if err := h.removeRoleUC.Execute(r.Context(), application.RemoveOfficeUserRoleInput{
			TenantID: tenantID,
			UserID:   userID,
			RoleName: roleName,
		}); err != nil {
			h.mapOfficeUserMutationErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// HandleListRoles GET /roles
func (h *OfficeUsersHandler) HandleListRoles() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := h.resolveTenantID(w, r); !ok {
			return
		}
		scope := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("scope")))
		if scope == "" {
			scope = "tenant"
		}
		items, err := h.listRolesUC.Execute(r.Context(), scope)
		if err != nil {
			if errors.Is(err, domain.ErrInvalidRoleCatalogScope) {
				apierror.BadRequest(w, "invalid scope (use tenant or platform)", nil)
				return
			}
			slog.Error("list roles catalog", "err", err)
			apierror.InternalServerError(w)
			return
		}
		type roleRow struct {
			Name        string `json:"name"`
			Scope       string `json:"scope"`
			Description string `json:"description"`
		}
		out := make([]roleRow, len(items))
		for i := range items {
			out[i] = roleRow{Name: items[i].Name, Scope: items[i].Scope, Description: items[i].Description}
		}
		apierror.JSONData(w, http.StatusOK, out)
	}
}

func (h *OfficeUsersHandler) mapOfficeUserErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrUserNotFound):
		apierror.NotFound(w, "user not found")
	case errors.Is(err, domain.ErrCrossTenantUser):
		apierror.NotFound(w, "user not found")
	default:
		slog.Error("office users", "err", err)
		apierror.InternalServerError(w)
	}
}

func (h *OfficeUsersHandler) mapOfficeUserMutationErr(w http.ResponseWriter, err error) {
	var ve *domain.ValidationError
	if errors.As(err, &ve) {
		apierror.BadRequest(w, "validation failed", []apierror.FieldError{
			{Field: ve.Field, Rule: ve.Rule, Message: ve.Message},
		})
		return
	}
	var ire *domain.InvalidTargetRoleError
	if errors.As(err, &ire) {
		apierror.BadRequest(w, ire.Error(), nil)
		return
	}
	var cue *domain.ConflictUserError
	if errors.As(err, &cue) {
		msg := "conflito com dados existentes"
		if cue.Field == "email" {
			msg = "email já cadastrado para este tenant"
		}
		if cue.Field == "role_name" {
			msg = "papel já atribuído a este utilizador"
		}
		apierror.Conflict(w, msg)
		return
	}
	if errors.Is(err, domain.ErrLastTenantAdmin) {
		apierror.ForbiddenWithCode(w, "LAST_TENANT_ADMIN", err.Error(), nil)
		return
	}
	if errors.Is(err, domain.ErrRoleAssignmentNotFound) {
		apierror.NotFound(w, "role assignment not found")
		return
	}
	h.mapOfficeUserErr(w, err)
}
