package application

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

func TestValidatePickupWithinRouteArea_RejectsDistantCity(t *testing.T) {
	anchors := []domain.LatLng{{Lat: -3.119, Lng: -60.021}} // Manaus
	err := validatePickupWithinRouteArea(-23.55, -46.63, anchors)
	require.Error(t, err)
	var outside *domain.PickupOutsideRouteAreaError
	assert.ErrorAs(t, err, &outside)
}

func TestValidatePickupWithinRouteArea_AcceptsNearClient(t *testing.T) {
	anchors := []domain.LatLng{{Lat: -23.55, Lng: -46.63}}
	err := validatePickupWithinRouteArea(-23.551, -46.634, anchors)
	assert.NoError(t, err)
}
