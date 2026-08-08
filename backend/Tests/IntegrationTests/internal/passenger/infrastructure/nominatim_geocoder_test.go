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

func TestNominatimAddressGeocoder_viaMockServer(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "br", r.URL.Query().Get("countrycodes"))
		assert.Contains(t, r.URL.Query().Get("q"), "Manaus")
		_ = json.NewEncoder(w).Encode([]map[string]string{{
			"lat":          "-3.1190275",
			"lon":          "-60.0217314",
			"display_name": "Rua Barão de Suruí, Flores, Manaus, AM, Brasil",
		}})
	}))
	t.Cleanup(srv.Close)

	g := infrastructure.NewNominatimAddressGeocoderWithBaseURL(srv.URL, srv.Client())
	got, err := g.Geocode(context.Background(), domain.AddressQuery{
		Address: "rua barão de suruí, 470, flores",
		City:    "Manaus",
		State:   "AM",
	})
	require.NoError(t, err)
	assert.InDelta(t, -3.1190275, got.Lat, 1e-6)
	assert.Contains(t, got.FormattedAddress, "Suruí")
}

func TestNominatimAddressGeocoder_EmptyResults(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]any{})
	}))
	t.Cleanup(srv.Close)
	g := infrastructure.NewNominatimAddressGeocoderWithBaseURL(srv.URL, srv.Client())
	_, err := g.Geocode(context.Background(), domain.AddressQuery{Address: "xyz invalid"})
	require.Error(t, err)
	var anf *domain.AddressNotFoundError
	require.ErrorAs(t, err, &anf)
}

func TestNominatimAddressGeocoder_HTTPError(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)
	g := infrastructure.NewNominatimAddressGeocoderWithBaseURL(srv.URL, srv.Client())
	_, err := g.Geocode(context.Background(), domain.AddressQuery{Address: "Rua A", City: "Manaus", State: "AM"})
	require.Error(t, err)
	var unavail *domain.GeocodeUnavailableError
	require.ErrorAs(t, err, &unavail)
}

func TestNominatimAddressGeocoder_InvalidLat(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]string{{"lat": "not-a-number", "lon": "-60.0", "display_name": "X"}})
	}))
	t.Cleanup(srv.Close)
	g := infrastructure.NewNominatimAddressGeocoderWithBaseURL(srv.URL, srv.Client())
	_, err := g.Geocode(context.Background(), domain.AddressQuery{Address: "Rua A"})
	require.Error(t, err)
	var anf *domain.AddressNotFoundError
	require.ErrorAs(t, err, &anf)
}
