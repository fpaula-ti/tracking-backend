package routeoptimization

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// VROOMClient is the private HTTP adapter. Browser clients never call VROOM.
type VROOMClient struct {
	baseURL string
	client  *http.Client
}

func NewVROOMClient(baseURL string) *VROOMClient {
	return &VROOMClient{baseURL: strings.TrimRight(baseURL, "/"), client: &http.Client{Timeout: 2 * time.Minute}}
}

type vroomRequest struct {
	Vehicles []vroomVehicle `json:"vehicles"`
	Jobs     []vroomJob     `json:"jobs"`
	Options  vroomOptions   `json:"options"`
}
type vroomVehicle struct {
	ID         int       `json:"id"`
	Start      []float64 `json:"start"`
	End        []float64 `json:"end"`
	Capacity   []int     `json:"capacity"`
	TimeWindow []int     `json:"time_window"`
	MaxTasks   int       `json:"max_tasks,omitempty"`
	Costs      struct {
		Fixed int64 `json:"fixed"`
	} `json:"costs"`
}
type vroomJob struct {
	ID       int       `json:"id"`
	Location []float64 `json:"location"`
	Pickup   []int     `json:"pickup"`
	Service  int       `json:"service"`
}
type vroomOptions struct {
	Geometry bool `json:"g"`
	Limit    int  `json:"l"`
}
type vroomResponse struct {
	Routes []struct {
		Vehicle  int    `json:"vehicle"`
		Distance int64  `json:"distance"`
		Duration int64  `json:"duration"`
		Geometry string `json:"geometry"`
		Steps    []struct {
			Type string `json:"type"`
			ID   int    `json:"id"`
		} `json:"steps"`
	} `json:"routes"`
	Unassigned []struct {
		ID int `json:"id"`
	} `json:"unassigned"`
}

func (c *VROOMClient) Solve(ctx context.Context, p Problem) (SolverResult, error) {
	if c == nil || c.baseURL == "" {
		return SolverResult{}, fmt.Errorf("VROOM endpoint is not configured")
	}
	reqPayload := vroomRequest{Options: vroomOptions{Geometry: true, Limit: 90}}
	// A dominant fixed cost gives vehicle count precedence over variable travel cost.
	fixedCost := int64(p.Profile.MaxRouteSeconds*len(p.Vehicles) + 1)
	for i, vehicle := range p.Vehicles {
		v := vroomVehicle{ID: i + 1, Start: []float64{vehicle.Start.Lng, vehicle.Start.Lat}, End: []float64{p.Destination.Lng, p.Destination.Lat}, Capacity: []int{vehicle.Capacity}, TimeWindow: []int{0, p.DeadlineSeconds}}
		v.Costs.Fixed = fixedCost
		reqPayload.Vehicles = append(reqPayload.Vehicles, v)
	}
	for _, stop := range p.Stops {
		reqPayload.Jobs = append(reqPayload.Jobs, vroomJob{ID: stop.ID, Location: []float64{stop.Location.Lng, stop.Location.Lat}, Pickup: []int{len(stop.PassengerIDs)}, Service: p.Profile.StopServiceSecond})
	}
	body, err := json.Marshal(reqPayload)
	if err != nil {
		return SolverResult{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/", bytes.NewReader(body))
	if err != nil {
		return SolverResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return SolverResult{}, fmt.Errorf("call VROOM: %w", err)
	}
	defer resp.Body.Close()
	var raw bytes.Buffer
	if _, err = raw.ReadFrom(resp.Body); err != nil {
		return SolverResult{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return SolverResult{}, fmt.Errorf("VROOM returned %s: %s", resp.Status, raw.String())
	}
	var decoded vroomResponse
	if err := json.Unmarshal(raw.Bytes(), &decoded); err != nil {
		return SolverResult{}, fmt.Errorf("decode VROOM response: %w", err)
	}
	out := SolverResult{Raw: raw.Bytes(), UnassignedStops: map[int]string{}}
	for _, unassigned := range decoded.Unassigned {
		out.UnassignedStops[unassigned.ID] = "time_or_capacity_violation"
	}
	for _, route := range decoded.Routes {
		if route.Vehicle < 1 || route.Vehicle > len(p.Vehicles) {
			return SolverResult{}, fmt.Errorf("VROOM returned unknown vehicle %d", route.Vehicle)
		}
		stops := make([]int, 0)
		for _, step := range route.Steps {
			if step.Type == "job" {
				stops = append(stops, step.ID)
			}
		}
		if len(stops) == 0 {
			continue
		}
		vehicle := p.Vehicles[route.Vehicle-1]
		out.Routes = append(out.Routes, SolverRoute{VehicleID: vehicle.ID, CarrierID: vehicle.CarrierID, DistanceMeters: route.Distance, DurationSeconds: route.Duration, StopIDs: stops, EncodedPolyline: route.Geometry})
	}
	return out, nil
}
