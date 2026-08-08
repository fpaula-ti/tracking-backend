package handler_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	identityhandler "github.com/FlavioVilaca/tracking/internal/identity/handler"
	"github.com/FlavioVilaca/tracking/internal/platform/config"
)

func TestRefreshCookieOptionsFromConfig_ProductionDefaults(t *testing.T) {
	t.Setenv("REFRESH_TOKEN_COOKIE_NAME", "custom_refresh")
	t.Setenv("REFRESH_COOKIE_SECURE", "true")
	t.Setenv("REFRESH_COOKIE_SAMESITE", "strict")
	t.Setenv("EXPOSE_REFRESH_TOKEN_IN_JSON", "false")

	opts := identityhandler.RefreshCookieOptionsFromConfig(&config.Config{Environment: "production"})
	assert.Equal(t, "custom_refresh", opts.Name)
	assert.True(t, opts.Secure)
	assert.Equal(t, http.SameSiteStrictMode, opts.SameSite)
	assert.False(t, opts.ExposeRefreshInJSON)
}

func TestRefreshCookieOptionsFromConfig_NilConfig(t *testing.T) {
	opts := identityhandler.RefreshCookieOptionsFromConfig(nil)
	assert.NotNil(t, opts)
	assert.True(t, opts.ExposeRefreshInJSON)
}
