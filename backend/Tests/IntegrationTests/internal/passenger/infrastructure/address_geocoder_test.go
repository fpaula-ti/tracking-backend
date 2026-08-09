package infrastructure_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/FlavioVilaca/tracking/internal/passenger/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/platform/config"
)

func TestNewAddressGeocoder_UsesPrivatePhotonInDevelopment(t *testing.T) {
	t.Parallel()
	cfg := &config.Config{Environment: "development", PhotonBaseURL: "http://photon:2322"}
	g := infrastructure.NewAddressGeocoder(cfg)
	assert.IsType(t, &infrastructure.PhotonAddressGeocoder{}, g)
}

func TestNewAddressGeocoder_UsesPrivatePhotonInProduction(t *testing.T) {
	t.Parallel()
	cfg := &config.Config{Environment: "production", PhotonBaseURL: "http://photon:2322"}
	g := infrastructure.NewAddressGeocoder(cfg)
	assert.IsType(t, &infrastructure.PhotonAddressGeocoder{}, g)
}

func TestNewAddressGeocoder_NilConfig_ReturnsPhotonAdapter(t *testing.T) {
	t.Parallel()
	g := infrastructure.NewAddressGeocoder(nil)
	assert.IsType(t, &infrastructure.PhotonAddressGeocoder{}, g)
}
