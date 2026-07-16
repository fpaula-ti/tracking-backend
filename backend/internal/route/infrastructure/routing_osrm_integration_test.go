//go:build osrm

package infrastructure_test

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/platform/config"
	"github.com/FlavioVilaca/tracking/internal/route/domain"
	"github.com/FlavioVilaca/tracking/internal/route/infrastructure"
)

func TestOSRMRoutingEngine_LiveManaus(t *testing.T) {
	base := os.Getenv("OSRM_BASE_URL")
	if base == "" {
		base = "http://localhost:5000"
	}
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, base+"/health", nil)
	if err != nil {
		t.Skip(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Skip("OSRM not reachable:", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Skip("OSRM health not OK")
	}

	cfg := &config.Config{OSRMBaseURL: base, OSRMTimeoutSec: 30, OSRMMaxRetries: 1}
	engine := infrastructure.NewOSRMRoutingEngine(base, client, cfg)
	res, err := engine.Route(context.Background(), []domain.LatLng{
		{Lat: -3.119, Lng: -60.021},
		{Lat: -3.105, Lng: -60.010},
	})
	require.NoError(t, err)
	require.Equal(t, domain.RoutingEngineOSRM, res.Engine)
	require.NotEmpty(t, res.EncodedPolyline)
}
