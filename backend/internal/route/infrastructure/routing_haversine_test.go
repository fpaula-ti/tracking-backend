package infrastructure_test

import (
	"context"
	"strings"
	"testing"

	polyline "github.com/twpayne/go-polyline"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
	"github.com/FlavioVilaca/tracking/internal/route/infrastructure"
)

func TestHaversineRoutingEngine_Route_EncodesGooglePolyline(t *testing.T) {
	t.Parallel()
	engine := infrastructure.HaversineRoutingEngine{AvgSpeedKmh: 40}
	pts := []domain.LatLng{
		{Lat: -3.119, Lng: -60.021},
		{Lat: -3.12, Lng: -60.02},
		{Lat: -3.13, Lng: -60.01},
	}
	res, err := engine.Route(context.Background(), pts)
	require.NoError(t, err)
	assert.Equal(t, domain.RoutingEngineHaversine, res.Engine)
	assert.Greater(t, res.DistanceKm, 0.0)
	assert.GreaterOrEqual(t, res.DurationMin, 1)
	assert.NotEmpty(t, strings.TrimSpace(res.EncodedPolyline))

	decoded, _, err := polyline.DecodeCoords([]byte(res.EncodedPolyline))
	require.NoError(t, err)
	require.Len(t, decoded, len(pts))
	for i, want := range pts {
		assert.InDelta(t, want.Lat, decoded[i][0], 1e-6)
		assert.InDelta(t, want.Lng, decoded[i][1], 1e-6)
	}
}

func TestHaversineRoutingEngine_NeedTwoPoints(t *testing.T) {
	t.Parallel()
	engine := infrastructure.HaversineRoutingEngine{}
	_, err := engine.Route(context.Background(), []domain.LatLng{{Lat: 1, Lng: 2}})
	require.Error(t, err)
}

func TestHaversineRoutingEngine_DefaultSpeed(t *testing.T) {
	t.Parallel()
	engine := infrastructure.HaversineRoutingEngine{AvgSpeedKmh: 0}
	res, err := engine.Route(context.Background(), []domain.LatLng{
		{Lat: -23.55, Lng: -46.63},
		{Lat: -23.56, Lng: -46.64},
	})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, res.DurationMin, 1)
}
