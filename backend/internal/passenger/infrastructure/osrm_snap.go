package infrastructure

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// OSRMRoadSnapper calls OSRM /nearest for map-click projection (RN-07.12).
type OSRMRoadSnapper struct {
	baseURL string
	client  *http.Client
}

func NewOSRMRoadSnapper(baseURL string, client *http.Client) *OSRMRoadSnapper {
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second}
	}
	return &OSRMRoadSnapper{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		client:  client,
	}
}

type osrmNearestResponse struct {
	Code      string `json:"code"`
	Waypoints []struct {
		Location [2]float64 `json:"location"`
		Distance float64    `json:"distance"`
	} `json:"waypoints"`
}

func (s *OSRMRoadSnapper) NearestOnRoad(ctx context.Context, lat, lng float64) (domain.RoadSnapResult, error) {
	if s.baseURL == "" {
		return domain.RoadSnapResult{}, &domain.RoadSnapUnavailableError{Cause: fmt.Errorf("OSRM base URL not configured")}
	}
	u := fmt.Sprintf("%s/nearest/v1/driving/%f,%f?number=1", s.baseURL, lng, lat)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return domain.RoadSnapResult{}, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return domain.RoadSnapResult{}, &domain.RoadSnapUnavailableError{Cause: err}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return domain.RoadSnapResult{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return domain.RoadSnapResult{}, &domain.RoadSnapUnavailableError{
			Cause: fmt.Errorf("OSRM status %d: %s", resp.StatusCode, truncate(string(body), 200)),
		}
	}
	var parsed osrmNearestResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return domain.RoadSnapResult{}, err
	}
	if parsed.Code != "Ok" || len(parsed.Waypoints) == 0 {
		return domain.RoadSnapResult{}, &domain.PickupPointNoRoadInRadiusError{DistanceM: -1, MaximumM: 0}
	}
	wp := parsed.Waypoints[0]
	if len(wp.Location) < 2 {
		return domain.RoadSnapResult{}, &domain.PickupPointNoRoadInRadiusError{DistanceM: -1, MaximumM: 0}
	}
	// OSRM returns [lng, lat].
	return domain.RoadSnapResult{
		Lng:       wp.Location[0],
		Lat:       wp.Location[1],
		DistanceM: wp.Distance,
	}, nil
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}

var _ domain.RoadSnapper = (*OSRMRoadSnapper)(nil)
