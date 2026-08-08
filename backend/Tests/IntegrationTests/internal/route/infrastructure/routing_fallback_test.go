package infrastructure_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/platform/config"
	"github.com/FlavioVilaca/tracking/internal/route/domain"
	"github.com/FlavioVilaca/tracking/internal/route/infrastructure"
)

type failPrimaryEngine struct{}

func (failPrimaryEngine) Route(context.Context, []domain.LatLng) (domain.RouteGeometryResult, error) {
	return domain.RouteGeometryResult{}, fmt.Errorf("OSRM status 503: unavailable")
}

func TestFallbackRoutingEngine_UsesHaversineOn503(t *testing.T) {
	t.Parallel()
	composite := infrastructure.FallbackRoutingEngine{
		Primary:  failPrimaryEngine{},
		Fallback: infrastructure.HaversineRoutingEngine{AvgSpeedKmh: 40},
	}
	res, err := composite.Route(context.Background(), []domain.LatLng{
		{Lat: -3.119, Lng: -60.021},
		{Lat: -3.105, Lng: -60.010},
	})
	require.NoError(t, err)
	assert.Equal(t, domain.RoutingEngineHaversineFallback, res.Engine)
	assert.Greater(t, res.DistanceKm, 0.0)
}

func TestFallbackRoutingEngine_NoFallbackOnNoRoute(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":"NoRoute","routes":[]}`))
	}))
	t.Cleanup(srv.Close)

	primary := infrastructure.NewOSRMRoutingEngine(srv.URL, srv.Client(), &config.Config{OSRMMaxRetries: 0})
	composite := infrastructure.FallbackRoutingEngine{
		Primary:  primary,
		Fallback: infrastructure.HaversineRoutingEngine{},
	}
	_, err := composite.Route(context.Background(), []domain.LatLng{
		{Lat: -3.119, Lng: -60.021},
		{Lat: -3.105, Lng: -60.010},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "NoRoute")
}

func TestFallbackRoutingEngine_BothFail(t *testing.T) {
	t.Parallel()
	composite := infrastructure.FallbackRoutingEngine{
		Primary:  failPrimaryEngine{},
		Fallback: infrastructure.HaversineRoutingEngine{AvgSpeedKmh: 0}, // invalid path with 1 point handled below
	}
	_, err := composite.Route(context.Background(), []domain.LatLng{{Lat: 0, Lng: 0}})
	require.Error(t, err)
}

func TestFallbackRoutingEngine_PrimaryOK(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"code":"Ok","routes":[{"distance":1000,"duration":120,"geometry":"abc"}]}`))
	}))
	t.Cleanup(srv.Close)

	primary := infrastructure.NewOSRMRoutingEngine(srv.URL, srv.Client(), &config.Config{})
	composite := infrastructure.FallbackRoutingEngine{
		Primary:  primary,
		Fallback: infrastructure.HaversineRoutingEngine{},
	}
	res, err := composite.Route(context.Background(), []domain.LatLng{
		{Lat: -3.119, Lng: -60.021},
		{Lat: -3.105, Lng: -60.010},
	})
	require.NoError(t, err)
	assert.Equal(t, domain.RoutingEngineOSRM, res.Engine)
}
