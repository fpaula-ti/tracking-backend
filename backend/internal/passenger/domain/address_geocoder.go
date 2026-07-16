package domain

import "context"

// AddressQuery is input for forward geocoding.
type AddressQuery struct {
	Address string
	City    string
	State   string
}

// GeocodeResult is a resolved WGS84 location.
type GeocodeResult struct {
	Lat               float64
	Lng               float64
	FormattedAddress string
}

// AddressGeocoder resolves free-text addresses to coordinates.
type AddressGeocoder interface {
	Geocode(ctx context.Context, q AddressQuery) (GeocodeResult, error)
}
