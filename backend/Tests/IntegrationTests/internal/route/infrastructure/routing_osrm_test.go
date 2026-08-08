package infrastructure_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/platform/config"
	"github.com/FlavioVilaca/tracking/internal/route/domain"
	"github.com/FlavioVilaca/tracking/internal/route/infrastructure"
)

func TestOSRMRoutingEngine_Route_OK(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.Path, "/route/v1/driving/")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": "Ok",
			"routes": []map[string]any{{
				"distance": 4200.5,
				"duration": 600.0,
				"geometry": "_p~iF~ps|U_ulLnnqC_mqNvxq`@",
			}},
		})
	}))
	t.Cleanup(srv.Close)

	cfg := &config.Config{OSRMTimeoutSec: 5, OSRMMaxRetries: 0}
	engine := infrastructure.NewOSRMRoutingEngine(srv.URL, srv.Client(), cfg)
	res, err := engine.Route(context.Background(), []domain.LatLng{
		{Lat: -3.119, Lng: -60.021},
		{Lat: -3.105, Lng: -60.010},
	})
	require.NoError(t, err)
	assert.Equal(t, domain.RoutingEngineOSRM, res.Engine)
	assert.Equal(t, 4.201, res.DistanceKm)
	assert.Equal(t, 10, res.DurationMin)
	assert.NotEmpty(t, res.EncodedPolyline)
}

func TestOSRMRoutingEngine_NoRoute(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"code": "NoRoute", "routes": []any{}})
	}))
	t.Cleanup(srv.Close)

	engine := infrastructure.NewOSRMRoutingEngine(srv.URL, srv.Client(), &config.Config{})
	_, err := engine.Route(context.Background(), []domain.LatLng{
		{Lat: -3.119, Lng: -60.021},
		{Lat: -3.105, Lng: -60.010},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "NoRoute")
}
