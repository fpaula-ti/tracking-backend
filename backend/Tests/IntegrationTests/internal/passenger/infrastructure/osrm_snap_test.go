package infrastructure_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
	"github.com/FlavioVilaca/tracking/internal/passenger/infrastructure"
)

func TestOSRMRoadSnapper_NearestOnRoad_OK(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.Path, "/nearest/v1/driving/")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": "Ok",
			"waypoints": []map[string]any{{
				"location": []float64{-60.021, -3.119},
				"distance": 4.2,
			}},
		})
	}))
	t.Cleanup(srv.Close)

	snapper := infrastructure.NewOSRMRoadSnapper(srv.URL, srv.Client())
	got, err := snapper.NearestOnRoad(context.Background(), -3.12, -60.02)
	require.NoError(t, err)
	assert.InDelta(t, -3.119, got.Lat, 1e-6)
	assert.InDelta(t, -60.021, got.Lng, 1e-6)
	assert.InDelta(t, 4.2, got.DistanceM, 1e-6)
}

func TestOSRMRoadSnapper_NearestOnRoad_NoWaypoints(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"code": "NoSegment", "waypoints": []any{}})
	}))
	t.Cleanup(srv.Close)

	snapper := infrastructure.NewOSRMRoadSnapper(srv.URL, srv.Client())
	_, err := snapper.NearestOnRoad(context.Background(), 0.5, 0.5)
	require.Error(t, err)
	var noRoad *domain.PickupPointNoRoadInRadiusError
	require.ErrorAs(t, err, &noRoad)
}

func TestOSRMRoadSnapper_EmptyBaseURL(t *testing.T) {
	t.Parallel()
	snapper := infrastructure.NewOSRMRoadSnapper("", nil)
	_, err := snapper.NearestOnRoad(context.Background(), -3.12, -60.02)
	require.Error(t, err)
	var unavail *domain.RoadSnapUnavailableError
	require.ErrorAs(t, err, &unavail)
}

func TestOSRMRoadSnapper_HTTPError(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("internal error payload that is longer than two hundred characters for truncate coverage in osrm snap error path internal error payload that is longer than two hundred characters for truncate coverage in osrm snap error path"))
	}))
	t.Cleanup(srv.Close)
	snapper := infrastructure.NewOSRMRoadSnapper(srv.URL, srv.Client())
	_, err := snapper.NearestOnRoad(context.Background(), -3.12, -60.02)
	require.Error(t, err)
	var unavail *domain.RoadSnapUnavailableError
	require.ErrorAs(t, err, &unavail)
}

func TestOSRMRoadSnapper_InvalidJSON(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not-json"))
	}))
	t.Cleanup(srv.Close)
	snapper := infrastructure.NewOSRMRoadSnapper(srv.URL, srv.Client())
	_, err := snapper.NearestOnRoad(context.Background(), -3.12, -60.02)
	require.Error(t, err)
}

func TestOSRMRoadSnapper_ShortWaypointLocation(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code":      "Ok",
			"waypoints": []map[string]any{},
		})
	}))
	t.Cleanup(srv.Close)
	snapper := infrastructure.NewOSRMRoadSnapper(srv.URL, srv.Client())
	_, err := snapper.NearestOnRoad(context.Background(), -3.12, -60.02)
	require.Error(t, err)
	var noRoad *domain.PickupPointNoRoadInRadiusError
	require.ErrorAs(t, err, &noRoad)
}
