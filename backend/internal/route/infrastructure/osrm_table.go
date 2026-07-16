package infrastructure

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/FlavioVilaca/tracking/internal/route/domain/planning"
)

// OSRMTableClient calls OSRM /table for a distance/duration matrix (RN-08.24).
type OSRMTableClient struct {
	baseURL string
	client  *http.Client
}

// NewOSRMTableClient constructs the client.
func NewOSRMTableClient(baseURL string, client *http.Client) *OSRMTableClient {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	return &OSRMTableClient{baseURL: strings.TrimRight(baseURL, "/"), client: client}
}

type osrmTableResponse struct {
	Code      string      `json:"code"`
	Durations [][]float64 `json:"durations"`
}

// DurationMatrix returns travel durations in seconds between coordinates (OSRM table).
func (c *OSRMTableClient) DurationMatrix(ctx context.Context, coords []struct{ Lat, Lng float64 }) (planning.DistanceMatrix, error) {
	if c.baseURL == "" {
		return nil, fmt.Errorf("OSRM base URL not configured")
	}
	if len(coords) == 0 {
		return nil, nil
	}
	if len(coords) == 1 {
		return planning.DistanceMatrix{{0}}, nil
	}
	var parts []string
	for _, p := range coords {
		parts = append(parts, fmt.Sprintf("%f,%f", p.Lng, p.Lat))
	}
	rawURL := fmt.Sprintf("%s/table/v1/driving/%s?annotations=duration",
		c.baseURL, strings.Join(parts, ";"))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("OSRM status %d: %s", resp.StatusCode, truncateOSRM(body, 200))
	}
	var parsed osrmTableResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	if strings.ToUpper(parsed.Code) != "OK" {
		return nil, fmt.Errorf("OSRM code %s", parsed.Code)
	}
	m := make(planning.DistanceMatrix, len(parsed.Durations))
	for i, row := range parsed.Durations {
		m[i] = make([]float64, len(row))
		for j, v := range row {
			if v < 0 || v != v {
				m[i][j] = 1e12
			} else {
				m[i][j] = v
			}
		}
	}
	return m, nil
}

func truncateOSRM(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n])
}
