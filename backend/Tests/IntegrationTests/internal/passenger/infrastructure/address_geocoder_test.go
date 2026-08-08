package infrastructure_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/FlavioVilaca/tracking/internal/passenger/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/platform/config"
)

func TestNewAddressGeocoder_DevelopmentWithoutGoogleKey_UsesNominatim(t *testing.T) {
	t.Parallel()
	cfg := &config.Config{Environment: "development", GoogleMapsAPIKey: ""}
	g := infrastructure.NewAddressGeocoder(cfg)
	assert.IsType(t, &infrastructure.NominatimAddressGeocoder{}, g)
}

func TestNewAddressGeocoder_WithGoogleKey_UsesGoogle(t *testing.T) {
	t.Parallel()
	cfg := &config.Config{Environment: "development", GoogleMapsAPIKey: "test-key"}
	g := infrastructure.NewAddressGeocoder(cfg)
	assert.IsType(t, &infrastructure.GoogleAddressGeocoder{}, g)
}

func TestNewAddressGeocoder_NilConfig_UsesGoogleStub(t *testing.T) {
	t.Parallel()
	g := infrastructure.NewAddressGeocoder(nil)
	assert.IsType(t, &infrastructure.GoogleAddressGeocoder{}, g)
}

func TestNewAddressGeocoder_ProductionWithoutKey_UsesGoogleStub(t *testing.T) {
	t.Parallel()
	cfg := &config.Config{Environment: "production", GoogleMapsAPIKey: ""}
	g := infrastructure.NewAddressGeocoder(cfg)
	assert.IsType(t, &infrastructure.GoogleAddressGeocoder{}, g)
}
