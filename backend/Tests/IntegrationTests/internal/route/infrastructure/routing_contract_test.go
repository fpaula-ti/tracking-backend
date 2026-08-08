package infrastructure_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/platform/config"
	"github.com/FlavioVilaca/tracking/internal/route/domain"
	"github.com/FlavioVilaca/tracking/internal/route/infrastructure"
)

// TestRoutingContract_OSRM_vs_Haversine_Manaus logs distance diff % (gate D2).
func TestRoutingContract_OSRM_vs_Haversine_Manaus(t *testing.T) {
	t.Parallel()
	pts := []domain.LatLng{
		{Lat: -3.119028, Lng: -60.021731},
		{Lat: -3.105120, Lng: -60.010450},
		{Lat: -3.098200, Lng: -59.990100},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": "Ok",
			"routes": []map[string]any{{
				"distance": 8500.0,
				"duration": 900.0,
				"geometry": "_p~iF~ps|U_ulL",
			}},
		})
	}))
	t.Cleanup(srv.Close)

	osrm := infrastructure.NewOSRMRoutingEngine(srv.URL, srv.Client(), &config.Config{})
	hav := infrastructure.HaversineRoutingEngine{AvgSpeedKmh: 40}

	osrmRes, err := osrm.Route(context.Background(), pts)
	require.NoError(t, err)
	havRes, err := hav.Route(context.Background(), pts)
	require.NoError(t, err)

	assert.Greater(t, osrmRes.DistanceKm, havRes.DistanceKm,
		"OSRM road distance should exceed great-circle stub for urban Manaus sample")

	diffPct := (osrmRes.DistanceKm - havRes.DistanceKm) / havRes.DistanceKm * 100
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	logger.Info("routing contract osrm vs haversine",
		"osrm_km", osrmRes.DistanceKm,
		"haversine_km", havRes.DistanceKm,
		"diff_percent", diffPct,
	)
	assert.Greater(t, diffPct, 5.0)
}
