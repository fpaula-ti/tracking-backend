package infrastructure

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// PhotonAddressGeocoder keeps geocoding inside the private service network.
// The browser receives suggestions only through the authenticated API proxy.
type PhotonAddressGeocoder struct {
	baseURL string
	client  *http.Client
}

func NewPhotonAddressGeocoder(baseURL string) *PhotonAddressGeocoder {
	return &PhotonAddressGeocoder{baseURL: strings.TrimRight(baseURL, "/"), client: &http.Client{Timeout: 10 * time.Second}}
}

func (g *PhotonAddressGeocoder) Geocode(ctx context.Context, q domain.AddressQuery) (domain.GeocodeResult, error) {
	if g == nil || g.baseURL == "" {
		return domain.GeocodeResult{}, &domain.GeocodeUnavailableError{Cause: fmt.Errorf("Photon endpoint is not configured")}
	}
	query := strings.TrimSpace(strings.Join([]string{q.Address, q.City, q.State}, ", "))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.baseURL+"/api?q="+url.QueryEscape(query)+"&limit=1", nil)
	if err != nil {
		return domain.GeocodeResult{}, err
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return domain.GeocodeResult{}, &domain.GeocodeUnavailableError{Cause: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return domain.GeocodeResult{}, &domain.GeocodeUnavailableError{Cause: fmt.Errorf("Photon returned %s", resp.Status)}
	}
	var payload struct {
		Features []struct {
			Geometry struct {
				Coordinates []float64 `json:"coordinates"`
			} `json:"geometry"`
			Properties struct {
				Name   string `json:"name"`
				Street string `json:"street"`
				City   string `json:"city"`
			} `json:"properties"`
		} `json:"features"`
	}
	if err = json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return domain.GeocodeResult{}, &domain.GeocodeUnavailableError{Cause: err}
	}
	if len(payload.Features) == 0 || len(payload.Features[0].Geometry.Coordinates) < 2 {
		return domain.GeocodeResult{}, &domain.AddressNotFoundError{}
	}
	f := payload.Features[0]
	formatted := strings.TrimSpace(strings.Join([]string{f.Properties.Name, f.Properties.Street, f.Properties.City}, ", "))
	if formatted == "" {
		formatted = query
	}
	return domain.GeocodeResult{Lng: f.Geometry.Coordinates[0], Lat: f.Geometry.Coordinates[1], FormattedAddress: formatted}, nil
}

var _ domain.AddressGeocoder = (*PhotonAddressGeocoder)(nil)
