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

func TestGoogleAddressGeocoder_viaMockServer(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.NotEmpty(t, r.URL.Query().Get("address"))
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "OK",
			"results": []map[string]any{{
				"formatted_address": "Rua A, Manaus - AM, Brasil",
				"geometry": map[string]any{
					"location": map[string]float64{"lat": -3.119, "lng": -60.021},
				},
			}},
		})
	}))
	t.Cleanup(srv.Close)

	g := infrastructure.NewGoogleAddressGeocoderWithBaseURL("key", srv.URL, srv.Client())
	got, err := g.Geocode(context.Background(), domain.AddressQuery{
		Address: "Rua A, 10, Centro",
		City:    "Manaus",
		State:   "AM",
	})
	require.NoError(t, err)
	assert.InDelta(t, -3.119, got.Lat, 1e-6)
}

func TestGoogleAddressGeocoder_ZERO_RESULTS(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ZERO_RESULTS", "results": []any{}})
	}))
	t.Cleanup(srv.Close)
	g := infrastructure.NewGoogleAddressGeocoderWithBaseURL("key", srv.URL, srv.Client())
	_, err := g.Geocode(context.Background(), domain.AddressQuery{Address: "xyz invalid"})
	require.Error(t, err)
	var anf *domain.AddressNotFoundError
	require.ErrorAs(t, err, &anf)
}

func TestGoogleAddressGeocoder_EmptyKey(t *testing.T) {
	t.Parallel()
	g := infrastructure.NewGoogleAddressGeocoder("", nil)
	_, err := g.Geocode(context.Background(), domain.AddressQuery{Address: "Rua A"})
	require.Error(t, err)
	var unavail *domain.GeocodeUnavailableError
	require.ErrorAs(t, err, &unavail)
}

func TestGoogleAddressGeocoder_REQUEST_DENIED(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "REQUEST_DENIED", "results": []any{}})
	}))
	t.Cleanup(srv.Close)
	g := infrastructure.NewGoogleAddressGeocoderWithBaseURL("key", srv.URL, srv.Client())
	_, err := g.Geocode(context.Background(), domain.AddressQuery{Address: "Rua A"})
	require.Error(t, err)
	var unavail *domain.GeocodeUnavailableError
	require.ErrorAs(t, err, &unavail)
}

func TestGoogleAddressGeocoder_OVER_QUERY_LIMIT(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "OVER_QUERY_LIMIT", "results": []any{}})
	}))
	t.Cleanup(srv.Close)
	g := infrastructure.NewGoogleAddressGeocoderWithBaseURL("key", srv.URL, srv.Client())
	_, err := g.Geocode(context.Background(), domain.AddressQuery{Address: "Rua A"})
	require.Error(t, err)
	var unavail *domain.GeocodeUnavailableError
	require.ErrorAs(t, err, &unavail)
}

func TestGoogleAddressGeocoder_HTTPError(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(srv.Close)
	g := infrastructure.NewGoogleAddressGeocoderWithBaseURL("key", srv.URL, srv.Client())
	_, err := g.Geocode(context.Background(), domain.AddressQuery{Address: "Rua A"})
	require.Error(t, err)
	var unavail *domain.GeocodeUnavailableError
	require.ErrorAs(t, err, &unavail)
}

func TestGoogleAddressGeocoder_OKWithoutResults(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "OK", "results": []any{}})
	}))
	t.Cleanup(srv.Close)
	g := infrastructure.NewGoogleAddressGeocoderWithBaseURL("key", srv.URL, srv.Client())
	_, err := g.Geocode(context.Background(), domain.AddressQuery{Address: "Rua A"})
	require.Error(t, err)
	var anf *domain.AddressNotFoundError
	require.ErrorAs(t, err, &anf)
}
