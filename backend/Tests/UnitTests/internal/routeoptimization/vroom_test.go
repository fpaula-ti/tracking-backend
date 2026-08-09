package routeoptimization_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	optimization "github.com/FlavioVilaca/tracking/internal/routeoptimization"
)

func TestVROOMClientBuildsCapacityWindowAndDominantVehicleCost(t *testing.T) {
	vehicleID := uuid.New()
	carrierID := uuid.New()
	passengerID := uuid.New()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		vehicles := body["vehicles"].([]any)
		require.Len(t, vehicles, 1)
		vehicle := vehicles[0].(map[string]any)
		require.Greater(t, vehicle["costs"].(map[string]any)["fixed"].(float64), float64(0))
		require.Equal(t, []any{float64(0), float64(28800)}, vehicle["time_window"])
		jobs := body["jobs"].([]any)
		require.Equal(t, []any{float64(1)}, jobs[0].(map[string]any)["pickup"])
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"routes":[{"vehicle":1,"distance":12000,"duration":1800,"geometry":"abc","steps":[{"type":"start"},{"type":"job","id":1},{"type":"end"}]}],"unassigned":[]}`))
	}))
	defer server.Close()
	problem := optimization.Problem{
		DeadlineSeconds: 28800,
		Destination:     optimization.Point{Lat: -3.1, Lng: -60.0},
		Profile:         optimization.Profile{MaxRouteSeconds: 7200, StopServiceSecond: 60},
		Vehicles:        []optimization.Vehicle{{ID: vehicleID, CarrierID: carrierID, Capacity: 40, Start: optimization.Point{Lat: -3.0, Lng: -60.1}}},
		Stops:           []optimization.Stop{{ID: 1, Location: optimization.Point{Lat: -3.05, Lng: -60.05}, PassengerIDs: []uuid.UUID{passengerID}}},
	}
	result, err := optimization.NewVROOMClient(server.URL).Solve(context.Background(), problem)
	require.NoError(t, err)
	require.Len(t, result.Routes, 1)
	require.Equal(t, vehicleID, result.Routes[0].VehicleID)
	require.Equal(t, []int{1}, result.Routes[0].StopIDs)
}
