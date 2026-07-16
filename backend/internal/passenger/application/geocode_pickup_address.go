package application

import (
	"context"
	"strings"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// GeocodePickupAddressUseCase resolves a street address to WGS84 coordinates.
type GeocodePickupAddressUseCase struct {
	geocoder domain.AddressGeocoder
}

func NewGeocodePickupAddressUseCase(geocoder domain.AddressGeocoder) *GeocodePickupAddressUseCase {
	return &GeocodePickupAddressUseCase{geocoder: geocoder}
}

type GeocodePickupAddressInput struct {
	Address string
	City    string
	State   string
}

type GeocodePickupAddressOutput struct {
	Lat               float64
	Lng               float64
	FormattedAddress string
}

func (uc *GeocodePickupAddressUseCase) Execute(ctx context.Context, in GeocodePickupAddressInput) (*GeocodePickupAddressOutput, error) {
	addr := strings.TrimSpace(in.Address)
	if addr == "" {
		return nil, &domain.ValidationError{Field: "address", Rule: "required", Message: "address is required"}
	}
	if len(addr) > 500 {
		return nil, &domain.ValidationError{Field: "address", Rule: "max_length", Message: "address too long"}
	}
	res, err := uc.geocoder.Geocode(ctx, domain.AddressQuery{
		Address: addr,
		City:    strings.TrimSpace(in.City),
		State:   strings.TrimSpace(in.State),
	})
	if err != nil {
		return nil, err
	}
	if res.Lat < -90 || res.Lat > 90 || res.Lng < -180 || res.Lng > 180 {
		return nil, &domain.AddressNotFoundError{Query: addr}
	}
	if !domain.IsUsableCoordinate(res.Lat, res.Lng) {
		return nil, &domain.AddressNotFoundError{Query: addr}
	}
	return &GeocodePickupAddressOutput{
		Lat:               res.Lat,
		Lng:               res.Lng,
		FormattedAddress: res.FormattedAddress,
	}, nil
}
