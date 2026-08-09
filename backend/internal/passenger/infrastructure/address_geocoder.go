package infrastructure

import (
	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/config"
)

// NewAddressGeocoder uses the private Photon service. No third-party geocoder is a
// runtime dependency of the product flow.
func NewAddressGeocoder(cfg *config.Config) domain.AddressGeocoder {
	if cfg == nil {
		return NewPhotonAddressGeocoder("")
	}
	return NewPhotonAddressGeocoder(cfg.PhotonBaseURL)
}
