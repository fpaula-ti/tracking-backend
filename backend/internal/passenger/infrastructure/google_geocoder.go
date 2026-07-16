package infrastructure

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// GoogleAddressGeocoder calls Google Geocoding API (server-side only).
type GoogleAddressGeocoder struct {
	apiKey  string
	baseURL string
	client  *http.Client
}

func NewGoogleAddressGeocoder(apiKey string, client *http.Client) *GoogleAddressGeocoder {
	return NewGoogleAddressGeocoderWithBaseURL(apiKey, "https://maps.googleapis.com/maps/api/geocode/json", client)
}

// NewGoogleAddressGeocoderWithBaseURL allows tests to point at a mock server.
func NewGoogleAddressGeocoderWithBaseURL(apiKey, baseURL string, client *http.Client) *GoogleAddressGeocoder {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &GoogleAddressGeocoder{
		apiKey:  strings.TrimSpace(apiKey),
		baseURL: strings.TrimSpace(baseURL),
		client:  client,
	}
}

type googleGeocodeResponse struct {
	Status  string `json:"status"`
	Results []struct {
		FormattedAddress string `json:"formatted_address"`
		Geometry         struct {
			Location struct {
				Lat float64 `json:"lat"`
				Lng float64 `json:"lng"`
			} `json:"location"`
		} `json:"geometry"`
	} `json:"results"`
}

func (g *GoogleAddressGeocoder) Geocode(ctx context.Context, q domain.AddressQuery) (domain.GeocodeResult, error) {
	if g.apiKey == "" {
		return domain.GeocodeResult{}, &domain.GeocodeUnavailableError{
			Cause: fmt.Errorf("GOOGLE_MAPS_API_KEY not configured"),
		}
	}
	query := buildGeocodeQuery(q)
	params := url.Values{}
	params.Set("address", query)
	params.Set("key", g.apiKey)
	params.Set("region", "br")
	params.Set("language", "pt-BR")
	reqURL := g.baseURL + "?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return domain.GeocodeResult{}, err
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return domain.GeocodeResult{}, &domain.GeocodeUnavailableError{Cause: err}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return domain.GeocodeResult{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return domain.GeocodeResult{}, &domain.GeocodeUnavailableError{
			Cause: fmt.Errorf("google geocode status %d", resp.StatusCode),
		}
	}
	var parsed googleGeocodeResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return domain.GeocodeResult{}, err
	}
	switch parsed.Status {
	case "OK":
		if len(parsed.Results) == 0 {
			return domain.GeocodeResult{}, &domain.AddressNotFoundError{Query: query}
		}
		r := parsed.Results[0]
		return domain.GeocodeResult{
			Lat:               r.Geometry.Location.Lat,
			Lng:               r.Geometry.Location.Lng,
			FormattedAddress: r.FormattedAddress,
		}, nil
	case "ZERO_RESULTS":
		return domain.GeocodeResult{}, &domain.AddressNotFoundError{Query: query}
	default:
		if parsed.Status == "REQUEST_DENIED" || parsed.Status == "OVER_QUERY_LIMIT" {
			return domain.GeocodeResult{}, &domain.GeocodeUnavailableError{
				Cause: fmt.Errorf("google geocode: %s", parsed.Status),
			}
		}
		return domain.GeocodeResult{}, &domain.AddressNotFoundError{Query: query}
	}
}

var _ domain.AddressGeocoder = (*GoogleAddressGeocoder)(nil)
