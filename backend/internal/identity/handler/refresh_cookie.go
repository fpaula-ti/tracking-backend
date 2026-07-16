package handler

import (
	"net/http"
	"os"
	"strings"

	"github.com/FlavioVilaca/tracking/internal/platform/config"
)

// Defaults align with RN-02.7 rotation: cookie scoped to auth routes only.
const (
	defaultRefreshCookieName = "tracking_refresh"
	// Path prefix shared by the SPA proxy (`/api`) and the API (`/api/v1/...`).
	defaultRefreshCookiePath = "/api"
	// MaxAge covers longest issued refresh (passenger 90d).
	defaultRefreshCookieMaxAgeSec = 90 * 24 * 60 * 60
)

// RefreshCookieOptions controls HttpOnly refresh cookie (P-02 / dados-gestao-usuarios-acesso.md §2).
type RefreshCookieOptions struct {
	Name                string
	Path                string
	MaxAgeSec           int
	Secure              bool
	SameSite            http.SameSite
	ExposeRefreshInJSON bool
}

// DefaultRefreshCookieOptions matches local HTTP dev (no Secure flag).
func DefaultRefreshCookieOptions() *RefreshCookieOptions {
	return &RefreshCookieOptions{
		Name:                defaultRefreshCookieName,
		Path:                defaultRefreshCookiePath,
		MaxAgeSec:           defaultRefreshCookieMaxAgeSec,
		Secure:              false,
		SameSite:            http.SameSiteLaxMode,
		ExposeRefreshInJSON: true,
	}
}

// RefreshCookieOptionsFromConfig builds options from app config and env overrides.
//
// Production defaults: Secure + SameSite=Strict, refresh token not duplicated in JSON
// (HttpOnly cookie only — mitigates XSS stealing refresh from response bodies).
//
// Env (optional):
//
//	REFRESH_TOKEN_COOKIE_NAME, REFRESH_TOKEN_COOKIE_PATH
//	EXPOSE_REFRESH_TOKEN_IN_JSON=true|false (default: true only when ENV=development)
//	REFRESH_COOKIE_SECURE=true|false (default: false for development, true otherwise)
//	REFRESH_COOKIE_SAMESITE=strict|lax|none (default strict when Secure, else lax)
func RefreshCookieOptionsFromConfig(cfg *config.Config) *RefreshCookieOptions {
	o := DefaultRefreshCookieOptions()
	if cfg == nil {
		return o
	}

	if v := strings.TrimSpace(os.Getenv("REFRESH_TOKEN_COOKIE_NAME")); v != "" {
		o.Name = v
	}
	if v := strings.TrimSpace(os.Getenv("REFRESH_TOKEN_COOKIE_PATH")); v != "" {
		o.Path = v
	}

	switch strings.ToLower(strings.TrimSpace(os.Getenv("EXPOSE_REFRESH_TOKEN_IN_JSON"))) {
	case "1", "true", "yes":
		o.ExposeRefreshInJSON = true
	case "0", "false", "no":
		o.ExposeRefreshInJSON = false
	default:
		o.ExposeRefreshInJSON = strings.EqualFold(cfg.Environment, "development")
	}

	secure := false
	switch strings.ToLower(strings.TrimSpace(os.Getenv("REFRESH_COOKIE_SECURE"))) {
	case "1", "true", "yes":
		secure = true
	case "0", "false", "no":
		secure = false
	default:
		secure = !strings.EqualFold(cfg.Environment, "development")
	}
	o.Secure = secure

	switch strings.ToLower(strings.TrimSpace(os.Getenv("REFRESH_COOKIE_SAMESITE"))) {
	case "none":
		o.SameSite = http.SameSiteNoneMode
		if !o.Secure {
			o.Secure = true
		}
	case "lax":
		o.SameSite = http.SameSiteLaxMode
	case "strict":
		o.SameSite = http.SameSiteStrictMode
	default:
		if o.Secure {
			o.SameSite = http.SameSiteStrictMode
		} else {
			o.SameSite = http.SameSiteLaxMode
		}
	}

	return o
}

func refreshRawFromRequest(r *http.Request, cookieName string) string {
	c, err := r.Cookie(cookieName)
	if err != nil || c == nil || c.Value == "" {
		return ""
	}
	return c.Value
}

func (h *AuthHandler) setRefreshTokenCookie(w http.ResponseWriter, raw string) {
	if raw == "" || h.refreshCookie == nil {
		return
	}
	o := h.refreshCookie
	http.SetCookie(w, &http.Cookie{
		Name:     o.Name,
		Value:    raw,
		Path:     o.Path,
		MaxAge:   o.MaxAgeSec,
		HttpOnly: true,
		Secure:   o.Secure,
		SameSite: o.SameSite,
	})
}

func (h *AuthHandler) clearRefreshTokenCookie(w http.ResponseWriter) {
	if h.refreshCookie == nil {
		return
	}
	o := h.refreshCookie
	http.SetCookie(w, &http.Cookie{
		Name:     o.Name,
		Value:    "",
		Path:     o.Path,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   o.Secure,
		SameSite: o.SameSite,
	})
}
