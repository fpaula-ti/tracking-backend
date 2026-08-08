package application_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/passenger/application"
	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

type stubGeocoder struct {
	res domain.GeocodeResult
	err error
}

func (s stubGeocoder) Geocode(context.Context, domain.AddressQuery) (domain.GeocodeResult, error) {
	return s.res, s.err
}

func TestGeocodePickupAddressUseCase_OK(t *testing.T) {
	t.Parallel()
	uc := application.NewGeocodePickupAddressUseCase(stubGeocoder{
		res: domain.GeocodeResult{Lat: -3.119, Lng: -60.021, FormattedAddress: "Manaus"},
	})
	out, err := uc.Execute(context.Background(), application.GeocodePickupAddressInput{
		Address: "Rua A, 10",
		City:    "Manaus",
		State:   "AM",
	})
	require.NoError(t, err)
	assert.InDelta(t, -3.119, out.Lat, 1e-6)
}

func TestGeocodePickupAddressUseCase_EmptyAddress(t *testing.T) {
	t.Parallel()
	uc := application.NewGeocodePickupAddressUseCase(stubGeocoder{})
	_, err := uc.Execute(context.Background(), application.GeocodePickupAddressInput{Address: "  "})
	require.Error(t, err)
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "address", ve.Field)
}
