// Package handler provides the HTTP routes for the identity (auth) bounded context.
package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/identity/application"
	"github.com/FlavioVilaca/tracking/internal/identity/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

// AuthHandler wires all identity/auth HTTP routes.
type AuthHandler struct {
	driverLoginUC          *application.DriverLoginUseCase
	driverChangePasswordUC *application.DriverChangePasswordUseCase
	driverResetPasswordUC  *application.AdminDriverResetPasswordUseCase
	passengerActivateUC    *application.PassengerActivateUseCase
	refreshTokenUC         *application.RefreshTokenUseCase
	logoutUC               *application.LogoutUseCase
	upsertDriverTokenUC    *application.UpsertDriverDeviceTokenUseCase
	upsertPassengerTokenUC *application.UpsertPassengerDeviceTokenUseCase
	createUserUC           *application.CreateUserUseCase
	officeLoginUC          *application.OfficeLoginUseCase
	officeChangePasswordUC *application.OfficeChangePasswordUseCase
	refreshCookie          *RefreshCookieOptions
}

// New wires all use cases into the handler.
func New(
	driverLoginUC *application.DriverLoginUseCase,
	driverChangePasswordUC *application.DriverChangePasswordUseCase,
	driverResetPasswordUC *application.AdminDriverResetPasswordUseCase,
	passengerActivateUC *application.PassengerActivateUseCase,
	refreshTokenUC *application.RefreshTokenUseCase,
	logoutUC *application.LogoutUseCase,
	upsertDriverTokenUC *application.UpsertDriverDeviceTokenUseCase,
	upsertPassengerTokenUC *application.UpsertPassengerDeviceTokenUseCase,
	createUserUC *application.CreateUserUseCase,
	officeLoginUC *application.OfficeLoginUseCase,
	officeChangePasswordUC *application.OfficeChangePasswordUseCase,
	refreshCookie *RefreshCookieOptions,
) *AuthHandler {
	if refreshCookie == nil {
		refreshCookie = DefaultRefreshCookieOptions()
	}
	return &AuthHandler{
		driverLoginUC:          driverLoginUC,
		driverChangePasswordUC: driverChangePasswordUC,
		driverResetPasswordUC:  driverResetPasswordUC,
		passengerActivateUC:    passengerActivateUC,
		refreshTokenUC:         refreshTokenUC,
		logoutUC:               logoutUC,
		upsertDriverTokenUC:    upsertDriverTokenUC,
		upsertPassengerTokenUC: upsertPassengerTokenUC,
		createUserUC:           createUserUC,
		officeLoginUC:          officeLoginUC,
		officeChangePasswordUC: officeChangePasswordUC,
		refreshCookie:          refreshCookie,
	}
}

// ─────────────────────────────────────────────
// Exported HandlerFunc accessors (for flexible routing in main.go / tests)
// ─────────────────────────────────────────────

func (h *AuthHandler) HandleDriverLogin() http.HandlerFunc          { return h.driverLogin }
func (h *AuthHandler) HandleOfficeLogin() http.HandlerFunc          { return h.officeLogin }
func (h *AuthHandler) HandleDriverChangePassword() http.HandlerFunc { return h.driverChangePassword }
func (h *AuthHandler) HandleOfficeChangePassword() http.HandlerFunc { return h.officeChangePassword }
func (h *AuthHandler) HandlePassengerActivate() http.HandlerFunc    { return h.passengerActivate }
func (h *AuthHandler) HandleRefreshToken() http.HandlerFunc         { return h.refreshToken }
func (h *AuthHandler) HandleLogout() http.HandlerFunc               { return h.logout }
func (h *AuthHandler) HandleAdminDriverResetPassword() http.HandlerFunc {
	return h.adminDriverResetPassword
}
func (h *AuthHandler) HandleUpsertDriverDeviceToken() http.HandlerFunc {
	return h.upsertDriverDeviceToken
}
func (h *AuthHandler) HandleUpsertPassengerDeviceToken() http.HandlerFunc {
	return h.upsertPassengerDeviceToken
}

func (h *AuthHandler) HandleCreateUser() http.HandlerFunc { return h.createUser }

// PublicRoutes returns routes that require no JWT.
func (h *AuthHandler) PublicRoutes() http.Handler {
	r := chi.NewRouter()
	r.Post("/driver/login", h.driverLogin)
	r.Post("/office/login", h.officeLogin)
	r.Post("/passenger/activate", h.passengerActivate)
	r.Post("/token/refresh", h.refreshToken)
	return r
}

// ProtectedRoutes returns routes that require a valid JWT.
func (h *AuthHandler) ProtectedRoutes() http.Handler {
	r := chi.NewRouter()
	r.Post("/driver/change-password", h.driverChangePassword)
	r.Post("/office/change-password", h.officeChangePassword)
	r.Post("/logout", h.logout)
	return r
}

// AdminRoutes returns routes requiring driver.manage permission.
func (h *AuthHandler) AdminRoutes() http.Handler {
	r := chi.NewRouter()
	r.Post("/drivers/{id}/reset-password", h.adminDriverResetPassword)
	return r
}

// DriverDeviceTokenRoutes returns device-token routes for the driver app.
func (h *AuthHandler) DriverDeviceTokenRoutes() http.Handler {
	r := chi.NewRouter()
	r.Put("/me/device-tokens", h.upsertDriverDeviceToken)
	return r
}

// PassengerDeviceTokenRoutes returns device-token routes for the passenger app.
func (h *AuthHandler) PassengerDeviceTokenRoutes() http.Handler {
	r := chi.NewRouter()
	r.Put("/me/device-tokens", h.upsertPassengerDeviceToken)
	return r
}

// ─────────────────────────────────────────────
// Request / Response DTOs
// ─────────────────────────────────────────────

type driverLoginRequest struct {
	TenantCode   string `json:"tenant_code"`
	PersonalCode string `json:"personal_code"`
	Password     string `json:"password"`
}

type officeLoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type officeLoginResponse struct {
	AccessToken          string `json:"access_token"`
	RefreshToken         string `json:"refresh_token,omitempty"`
	TempPasswordRequired bool   `json:"temp_password_required"`
	Role                 string `json:"role,omitempty"`
	Scope                string `json:"scope,omitempty"`
}

type tokenPairResponse struct {
	AccessToken          string `json:"access_token"`
	RefreshToken         string `json:"refresh_token,omitempty"`
	TempPasswordRequired bool   `json:"temp_password_required"`
}

type driverChangePasswordRequest struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
}

type passengerActivateRequest struct {
	ActivationCode string `json:"activation_code"`
}

type refreshTokenRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type logoutRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type adminResetPasswordRequest struct {
	NewPassword string `json:"new_password"`
}

type deviceTokenRequest struct {
	FCMToken   string `json:"fcm_token"`
	Platform   string `json:"platform"`
	AppVersion string `json:"app_version,omitempty"`
}

type createUserRequest struct {
	Name     string  `json:"name"`
	Email    string  `json:"email"`
	Phone    *string `json:"phone,omitempty"`
	Sector   *string `json:"sector,omitempty"`
	RoleName string  `json:"role_name"`
	TenantID *string `json:"tenant_id,omitempty"`
	Password *string `json:"password,omitempty"`
}

// ─────────────────────────────────────────────
// Handlers
// ─────────────────────────────────────────────

func (h *AuthHandler) officeLogin(w http.ResponseWriter, r *http.Request) {
	var req officeLoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid request body", nil)
		return
	}

	if strings.TrimSpace(req.Email) == "" || req.Password == "" {
		apierror.BadRequest(w, "email and password are required", nil)
		return
	}

	out, err := h.officeLoginUC.Execute(r.Context(), application.OfficeLoginInput{
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		h.mapAuthError(w, err)
		return
	}

	h.setRefreshTokenCookie(w, out.RefreshToken)
	resp := officeLoginResponse{
		AccessToken:          out.AccessToken,
		TempPasswordRequired: out.TempPasswordRequired,
		Role:                 out.Role,
		Scope:                out.Scope,
	}
	if h.refreshCookie.ExposeRefreshInJSON {
		resp.RefreshToken = out.RefreshToken
	}
	apierror.JSONData(w, http.StatusOK, resp)
}

func (h *AuthHandler) driverLogin(w http.ResponseWriter, r *http.Request) {
	var req driverLoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid request body", nil)
		return
	}

	if req.TenantCode == "" || req.PersonalCode == "" || req.Password == "" {
		apierror.BadRequest(w, "tenant_code, personal_code and password are required", nil)
		return
	}

	out, err := h.driverLoginUC.Execute(r.Context(), application.DriverLoginInput{
		TenantCode:   req.TenantCode,
		PersonalCode: req.PersonalCode,
		Password:     req.Password,
	})
	if err != nil {
		h.mapAuthError(w, err)
		return
	}

	h.setRefreshTokenCookie(w, out.RefreshToken)
	resp := tokenPairResponse{
		AccessToken:          out.AccessToken,
		TempPasswordRequired: out.TempPasswordRequired,
	}
	if h.refreshCookie.ExposeRefreshInJSON {
		resp.RefreshToken = out.RefreshToken
	}
	apierror.JSONData(w, http.StatusOK, resp)
}

func (h *AuthHandler) driverChangePassword(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())

	var req driverChangePasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid request body", nil)
		return
	}

	if req.OldPassword == "" || req.NewPassword == "" {
		apierror.BadRequest(w, "old_password and new_password are required", nil)
		return
	}

	out, err := h.driverChangePasswordUC.Execute(r.Context(), application.DriverChangePasswordInput{
		UserID:      userID,
		OldPassword: req.OldPassword,
		NewPassword: req.NewPassword,
	})
	if err != nil {
		h.mapAuthError(w, err)
		return
	}

	h.setRefreshTokenCookie(w, out.RefreshToken)
	resp := tokenPairResponse{AccessToken: out.AccessToken}
	if h.refreshCookie.ExposeRefreshInJSON {
		resp.RefreshToken = out.RefreshToken
	}
	apierror.JSONData(w, http.StatusOK, resp)
}

func (h *AuthHandler) officeChangePassword(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())

	var req driverChangePasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid request body", nil)
		return
	}

	if req.OldPassword == "" || req.NewPassword == "" {
		apierror.BadRequest(w, "old_password and new_password are required", nil)
		return
	}

	out, err := h.officeChangePasswordUC.Execute(r.Context(), application.OfficeChangePasswordInput{
		UserID:      userID,
		OldPassword: req.OldPassword,
		NewPassword: req.NewPassword,
	})
	if err != nil {
		h.mapAuthError(w, err)
		return
	}

	h.setRefreshTokenCookie(w, out.RefreshToken)
	resp := tokenPairResponse{AccessToken: out.AccessToken}
	if h.refreshCookie.ExposeRefreshInJSON {
		resp.RefreshToken = out.RefreshToken
	}
	apierror.JSONData(w, http.StatusOK, resp)
}

func (h *AuthHandler) passengerActivate(w http.ResponseWriter, r *http.Request) {
	var req passengerActivateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid request body", nil)
		return
	}

	code := strings.TrimSpace(req.ActivationCode)
	if code == "" {
		apierror.BadRequest(w, "activation_code is required", nil)
		return
	}

	out, err := h.passengerActivateUC.Execute(r.Context(), application.PassengerActivateInput{
		ActivationCode: code,
	})
	if err != nil {
		h.mapAuthError(w, err)
		return
	}

	h.setRefreshTokenCookie(w, out.RefreshToken)
	resp := tokenPairResponse{AccessToken: out.AccessToken}
	if h.refreshCookie.ExposeRefreshInJSON {
		resp.RefreshToken = out.RefreshToken
	}
	apierror.JSONData(w, http.StatusOK, resp)
}

func (h *AuthHandler) refreshToken(w http.ResponseWriter, r *http.Request) {
	var req refreshTokenRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}

	raw := refreshRawFromRequest(r, h.refreshCookie.Name)
	if raw == "" {
		raw = req.RefreshToken
	}
	if raw == "" {
		apierror.BadRequest(w, "refresh_token is required (cookie or body)", nil)
		return
	}

	out, err := h.refreshTokenUC.Execute(r.Context(), application.RefreshTokenInput{
		RawToken: raw,
	})
	if err != nil {
		h.mapAuthError(w, err)
		return
	}

	h.setRefreshTokenCookie(w, out.RefreshToken)
	resp := tokenPairResponse{AccessToken: out.AccessToken}
	if h.refreshCookie.ExposeRefreshInJSON {
		resp.RefreshToken = out.RefreshToken
	}
	apierror.JSONData(w, http.StatusOK, resp)
}

func (h *AuthHandler) logout(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())

	var req logoutRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	raw := refreshRawFromRequest(r, h.refreshCookie.Name)
	if raw == "" {
		raw = req.RefreshToken
	}

	if err := h.logoutUC.Execute(r.Context(), userID, raw); err != nil {
		apierror.InternalServerError(w)
		return
	}

	h.clearRefreshTokenCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) adminDriverResetPassword(w http.ResponseWriter, r *http.Request) {
	driverID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		apierror.BadRequest(w, "invalid driver id", nil)
		return
	}

	var req adminResetPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid request body", nil)
		return
	}

	if req.NewPassword == "" {
		apierror.BadRequest(w, "new_password is required", nil)
		return
	}

	if err := h.driverResetPasswordUC.Execute(r.Context(), application.AdminDriverResetPasswordInput{
		DriverUserID: driverID,
		NewPassword:  req.NewPassword,
	}); err != nil {
		h.mapAuthError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) upsertDriverDeviceToken(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	tenantID := middleware.TenantIDFromContext(r.Context())

	var req deviceTokenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid request body", nil)
		return
	}

	if req.FCMToken == "" || req.Platform == "" {
		apierror.BadRequest(w, "fcm_token and platform are required", nil)
		return
	}

	platform := domain.DevicePlatform(req.Platform)
	if platform != domain.PlatformAndroid && platform != domain.PlatformIOS {
		apierror.BadRequest(w, "platform must be 'android' or 'ios'", nil)
		return
	}

	if err := h.upsertDriverTokenUC.Execute(r.Context(), application.UpsertDeviceTokenInput{
		Token: domain.DeviceToken{
			UserID:     userID,
			TenantID:   tenantID,
			FCMToken:   req.FCMToken,
			Platform:   platform,
			AppVersion: req.AppVersion,
		},
	}); err != nil {
		apierror.InternalServerError(w)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) upsertPassengerDeviceToken(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	tenantID := middleware.TenantIDFromContext(r.Context())

	var req deviceTokenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid request body", nil)
		return
	}

	if req.FCMToken == "" || req.Platform == "" {
		apierror.BadRequest(w, "fcm_token and platform are required", nil)
		return
	}

	platform := domain.DevicePlatform(req.Platform)
	if platform != domain.PlatformAndroid && platform != domain.PlatformIOS {
		apierror.BadRequest(w, "platform must be 'android' or 'ios'", nil)
		return
	}

	if err := h.upsertPassengerTokenUC.Execute(r.Context(), application.UpsertDeviceTokenInput{
		Token: domain.DeviceToken{
			UserID:     userID,
			TenantID:   tenantID,
			FCMToken:   req.FCMToken,
			Platform:   platform,
			AppVersion: req.AppVersion,
		},
	}); err != nil {
		apierror.InternalServerError(w)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) createUser(w http.ResponseWriter, r *http.Request) {
	role := middleware.UserRoleFromContext(r.Context())

	var req createUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.BadRequest(w, "invalid request body", nil)
		return
	}

	var targetTenant uuid.UUID
	ctxTenant, hasCtxTenant := middleware.TenantIDFromContextOK(r.Context())
	isPlatform := strings.HasPrefix(role, "platform_")

	if isPlatform {
		// Policy: platform_* does not operate within a tenant. The only supported
		// flow is provisioning the first tenant_admin, bound by X-Active-Tenant-ID
		// (PlatformActiveTenantFromHeader). Keep `tenant_id` body as a legacy fallback.
		if hasCtxTenant {
			targetTenant = ctxTenant
		} else {
			if req.TenantID == nil || strings.TrimSpace(*req.TenantID) == "" {
				apierror.BadRequest(w, "tenant_id is required for platform users", nil)
				return
			}
			tid, err := uuid.Parse(strings.TrimSpace(*req.TenantID))
			if err != nil {
				apierror.BadRequest(w, "invalid tenant_id", nil)
				return
			}
			targetTenant = tid
		}
	} else {
		if !hasCtxTenant {
			apierror.Forbidden(w, "tenant scope required")
			return
		}
		targetTenant = ctxTenant
		if req.TenantID != nil && strings.TrimSpace(*req.TenantID) != "" {
			other, err := uuid.Parse(strings.TrimSpace(*req.TenantID))
			if err != nil {
				apierror.BadRequest(w, "invalid tenant_id", nil)
				return
			}
			if other != ctxTenant {
				apierror.Forbidden(w, "cross-tenant access denied")
				return
			}
		}
	}

	out, err := h.createUserUC.Execute(r.Context(), application.CreateUserInput{
		CallerRole:     role,
		TargetTenantID: targetTenant,
		Name:           req.Name,
		Email:          req.Email,
		Phone:          req.Phone,
		Sector:         req.Sector,
		RoleName:       req.RoleName,
		Password:       req.Password,
	})
	if err != nil {
		h.mapCreateUserError(w, err)
		return
	}

	emailNorm := strings.TrimSpace(strings.ToLower(req.Email))
	resp := map[string]any{
		"id":     out.UserID.String(),
		"name":   strings.TrimSpace(req.Name),
		"email":  emailNorm,
		"status": "active",
		"roles":  []string{req.RoleName},
	}
	if req.Phone != nil && strings.TrimSpace(*req.Phone) != "" {
		resp["phone"] = strings.TrimSpace(*req.Phone)
	}
	if req.Sector != nil && strings.TrimSpace(*req.Sector) != "" {
		resp["sector"] = strings.TrimSpace(*req.Sector)
	}
	apierror.JSONData(w, http.StatusCreated, resp)
}

// ─────────────────────────────────────────────
// Error mapping
// ─────────────────────────────────────────────

func (h *AuthHandler) mapAuthError(w http.ResponseWriter, err error) {
	switch err {
	case domain.ErrInvalidCredentials:
		apierror.UnauthorizedWithCode(w, CodeInvalidCredentials, "invalid credentials", nil)
	case domain.ErrInvalidActivationCode:
		apierror.UnauthorizedWithCode(w, CodeInvalidActivationCode, "invalid activation code", nil)
	case domain.ErrAccountLocked:
		h.writeForbidden(w, CodeAccountLocked, "account is locked")
	case domain.ErrTenantSuspended:
		h.writeForbidden(w, CodeTenantSuspended, "tenant is suspended")
	case domain.ErrTokenInvalid:
		apierror.UnauthorizedWithCode(w, CodeInvalidToken, "token is invalid or expired", nil)
	case domain.ErrTokenRevoked:
		apierror.UnauthorizedWithCode(w, CodeRefreshTokenRevoked, "token has been revoked", nil)
	case domain.ErrAlreadyActivated:
		apierror.ConflictWithCode(w, CodeAlreadyActivated, "passenger already activated")
	case domain.ErrActivationCodeUsed:
		apierror.UnauthorizedWithCode(w, CodeActivationCodeUsed, "activation code already used", nil)
	case domain.ErrWeakPassword:
		apierror.BadRequest(w, "password does not meet requirements", nil)
	case domain.ErrOldPasswordWrong:
		apierror.UnprocessableEntity(w, "old password is incorrect")
	case domain.ErrForbiddenRole:
		apierror.Forbidden(w, "insufficient permissions")
	case domain.ErrUserNotFound:
		apierror.NotFound(w, "user not found")
	case domain.ErrDriverCredentialsNotFound:
		apierror.NotFound(w, "driver credentials not found")
	case domain.ErrOfficeCredentialsNotFound:
		apierror.UnauthorizedWithCode(w, CodeInvalidCredentials, "invalid credentials", nil)
	case domain.ErrUserInactive:
		h.writeForbidden(w, CodeUserInactive, "user is inactive")
	default:
		slog.Error("auth handler: unmapped error", "err", err)
		apierror.InternalServerError(w)
	}
}

func (h *AuthHandler) writeForbidden(w http.ResponseWriter, code, message string) {
	apierror.ForbiddenWithCode(w, code, message, nil)
}

func (h *AuthHandler) mapCreateUserError(w http.ResponseWriter, err error) {
	var ve *domain.ValidationError
	if errors.As(err, &ve) {
		apierror.BadRequest(w, "validation failed", []apierror.FieldError{
			{Field: ve.Field, Rule: ve.Rule, Message: ve.Message},
		})
		return
	}

	var fre *domain.ForbiddenRoleAssignmentError
	if errors.As(err, &fre) {
		apierror.ForbiddenWithCode(w, "FORBIDDEN_ROLE_ASSIGNMENT", fre.Error(), nil)
		return
	}

	var ire *domain.InvalidTargetRoleError
	if errors.As(err, &ire) {
		apierror.BadRequest(w, ire.Error(), nil)
		return
	}

	var cue *domain.ConflictUserError
	if errors.As(err, &cue) {
		apierror.Conflict(w, "email already registered for this tenant")
		return
	}

	apierror.InternalServerError(w)
}
