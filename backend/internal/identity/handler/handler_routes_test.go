package handler_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	identityhandler "github.com/FlavioVilaca/tracking/internal/identity/handler"
)

func TestAuthHandler_RouteBuilders(t *testing.T) {
	h := identityhandler.New(
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
	)
	require.NotNil(t, h)

	assert.NotEmpty(t, h.PublicRoutes())
	assert.NotEmpty(t, h.ProtectedRoutes())
	assert.NotEmpty(t, h.AdminRoutes())
	assert.NotEmpty(t, h.DriverDeviceTokenRoutes())
	assert.NotEmpty(t, h.PassengerDeviceTokenRoutes())
}
