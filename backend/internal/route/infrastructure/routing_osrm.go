package infrastructure

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"

	"github.com/FlavioVilaca/tracking/internal/platform/config"
	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// OSRMRoutingEngine calls OSRM /route/v1/driving for sequential route geometry (RN-08.4, gate D2).
type OSRMRoutingEngine struct {
	baseURL    string
	client     *http.Client
	maxRetries int
}

// NewOSRMRoutingEngine constructs the engine.
func NewOSRMRoutingEngine(baseURL string, client *http.Client, cfg *config.Config) *OSRMRoutingEngine {
	if client == nil {
		client = NewOSRMHTTPClient(cfg)
	}
	retries := 1
	if cfg != nil {
		retries = cfg.OSRMMaxRetries
	}
	return &OSRMRoutingEngine{
		baseURL:    strings.TrimRight(baseURL, "/"),
		client:     client,
		maxRetries: retries,
	}
}

type osrmRouteResponse struct {
	Code   string `json:"code"`
	Routes []struct {
		Distance float64 `json:"distance"`
		Duration float64 `json:"duration"`
		Geometry string  `json:"geometry"`
	} `json:"routes"`
}

// Route implements domain.RoutingEngine.
func (e *OSRMRoutingEngine) Route(ctx context.Context, points []domain.LatLng) (domain.RouteGeometryResult, error) {
	if len(points) < 2 {
		return domain.RouteGeometryResult{}, fmt.Errorf("need at least two coordinates")
	}
	if e.baseURL == "" {
		return domain.RouteGeometryResult{}, fmt.Errorf("OSRM base URL not configured")
	}
	var parts []string
	for _, p := range points {
		parts = append(parts, fmt.Sprintf("%f,%f", p.Lng, p.Lat))
	}
	rawURL := fmt.Sprintf("%s/route/v1/driving/%s?overview=full&geometries=polyline&steps=false",
		e.baseURL, strings.Join(parts, ";"))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return domain.RouteGeometryResult{}, err
	}
	resp, err := osrmDoGET(e.client, e.maxRetries, req)
	if err != nil {
		return domain.RouteGeometryResult{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return domain.RouteGeometryResult{}, fmt.Errorf("OSRM status %d: %s", resp.StatusCode, truncateOSRM(body, 200))
	}
	var parsed osrmRouteResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return domain.RouteGeometryResult{}, err
	}
	code := strings.ToUpper(parsed.Code)
	if code != "OK" {
		return domain.RouteGeometryResult{}, fmt.Errorf("OSRM code %s", parsed.Code)
	}
	if len(parsed.Routes) == 0 || parsed.Routes[0].Geometry == "" {
		return domain.RouteGeometryResult{}, fmt.Errorf("OSRM empty route")
	}
	r0 := parsed.Routes[0]
	distanceKm := math.Round(r0.Distance/1000.0*1000) / 1000
	durationMin := int(math.Ceil(r0.Duration / 60))
	if durationMin < 1 {
		durationMin = 1
	}
	return domain.RouteGeometryResult{
		EncodedPolyline: r0.Geometry,
		DistanceKm:      distanceKm,
		DurationMin:     durationMin,
		Engine:          domain.RoutingEngineOSRM,
	}, nil
}

var _ domain.RoutingEngine = (*OSRMRoutingEngine)(nil)

func truncateOSRM(body []byte, limit int) string {
	text := string(body)
	if len(text) > limit {
		return text[:limit]
	}
	return text
}
