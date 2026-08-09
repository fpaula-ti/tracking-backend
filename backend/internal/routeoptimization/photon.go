package routeoptimization

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// PhotonClient is a private geocoding adapter. The public Photon endpoint is
// intentionally never sent to web or mobile clients.
type PhotonClient struct {
	baseURL string
	client  *http.Client
}

func NewPhotonClient(baseURL string) *PhotonClient {
	return &PhotonClient{baseURL: strings.TrimRight(baseURL, "/"), client: &http.Client{Timeout: 10 * time.Second}}
}
func (c *PhotonClient) Search(ctx context.Context, query string) (json.RawMessage, error) {
	return c.get(ctx, "/api?q="+url.QueryEscape(query)+"&limit=8")
}
func (c *PhotonClient) Reverse(ctx context.Context, lat, lng float64) (json.RawMessage, error) {
	return c.get(ctx, "/reverse?lat="+strconv.FormatFloat(lat, 'f', 7, 64)+"&lon="+strconv.FormatFloat(lng, 'f', 7, 64))
}
func (c *PhotonClient) get(ctx context.Context, path string) (json.RawMessage, error) {
	if c == nil || c.baseURL == "" {
		return nil, fmt.Errorf("Photon endpoint is not configured")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var body json.RawMessage
	if err = json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("Photon returned %s", resp.Status)
	}
	return body, nil
}
