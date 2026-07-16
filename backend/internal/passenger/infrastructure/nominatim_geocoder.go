package infrastructure

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

const defaultNominatimBaseURL = "https://nominatim.openstreetmap.org/search"
const nominatimUserAgent = "TrackingDevGeocoder/1.0 (local development; contact dev@tracking.local)"

// NominatimAddressGeocoder resolves addresses via OpenStreetMap Nominatim (development fallback only).
type NominatimAddressGeocoder struct {
	baseURL string
	client  *http.Client
}

func NewNominatimAddressGeocoder(client *http.Client) *NominatimAddressGeocoder {
	return NewNominatimAddressGeocoderWithBaseURL(defaultNominatimBaseURL, client)
}

func NewNominatimAddressGeocoderWithBaseURL(baseURL string, client *http.Client) *NominatimAddressGeocoder {
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second}
	}
	return &NominatimAddressGeocoder{
		baseURL: strings.TrimSpace(baseURL),
		client:  client,
	}
}

type nominatimSearchHit struct {
	Lat         string `json:"lat"`
	Lon         string `json:"lon"`
	DisplayName string `json:"display_name"`
}

func (n *NominatimAddressGeocoder) Geocode(ctx context.Context, q domain.AddressQuery) (domain.GeocodeResult, error) {
	query := buildGeocodeQuery(q)
	params := url.Values{}
	params.Set("q", query)
	params.Set("format", "json")
	params.Set("limit", "1")
	params.Set("countrycodes", "br")
	reqURL := n.baseURL + "?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return domain.GeocodeResult{}, err
	}
	req.Header.Set("User-Agent", nominatimUserAgent)
	req.Header.Set("Accept-Language", "pt-BR")

	resp, err := n.client.Do(req)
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
			Cause: fmt.Errorf("nominatim status %d", resp.StatusCode),
		}
	}
	var hits []nominatimSearchHit
	if err := json.Unmarshal(body, &hits); err != nil {
		return domain.GeocodeResult{}, err
	}
	if len(hits) == 0 {
		return domain.GeocodeResult{}, &domain.AddressNotFoundError{Query: query}
	}
	h := hits[0]
	lat, err := strconv.ParseFloat(h.Lat, 64)
	if err != nil {
		return domain.GeocodeResult{}, &domain.AddressNotFoundError{Query: query}
	}
	lng, err := strconv.ParseFloat(h.Lon, 64)
	if err != nil {
		return domain.GeocodeResult{}, &domain.AddressNotFoundError{Query: query}
	}
	return domain.GeocodeResult{
		Lat:               lat,
		Lng:               lng,
		FormattedAddress: strings.TrimSpace(h.DisplayName),
	}, nil
}

var _ domain.AddressGeocoder = (*NominatimAddressGeocoder)(nil)
