package infrastructure

import (
	"log/slog"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/config"
)

// NewAddressGeocoder picks Google Geocoding when configured; in development without a key,
// falls back to Nominatim (OSM) so local pickup-address search works out of the box.
func NewAddressGeocoder(cfg *config.Config) domain.AddressGeocoder {
	if cfg == nil {
		return NewGoogleAddressGeocoder("", nil)
	}
	if cfg.GoogleMapsAPIKey != "" {
		return NewGoogleAddressGeocoder(cfg.GoogleMapsAPIKey, nil)
	}
	if cfg.IsDevelopment() {
		slog.Warn("GOOGLE_MAPS_API_KEY unset: using Nominatim geocoder (development only)")
		return NewNominatimAddressGeocoder(nil)
	}
	return NewGoogleAddressGeocoder("", nil)
}
