package application

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

func TestDecodePolylineAnchorPoints_ValidEncoded(t *testing.T) {
	// Small polyline near São Paulo (precision 5).
	encoded := "_p~iF~ps|U_ulLnnqC_mqNvxq`@"
	got := decodePolylineAnchorPoints(encoded)
	require.NotEmpty(t, got)
	for _, a := range got {
		assert.True(t, domain.IsUsableCoordinate(a.Lat, a.Lng))
	}
}

func TestDecodePolylineAnchorPoints_EmptyAndStub(t *testing.T) {
	assert.Nil(t, decodePolylineAnchorPoints(""))
	assert.Nil(t, decodePolylineAnchorPoints("haversine_stub"))
	assert.Nil(t, decodePolylineAnchorPoints("not-valid-polyline"))
}

func TestBuildRoutePickupAnchors_IncludesClientAndExisting(t *testing.T) {
	routeCtx := &domain.RoutePickupAnchorContext{
		ClientLat: -23.55, ClientLng: -46.63,
	}
	existing := []domain.PickupPoint{{Lat: -23.56, Lng: -46.64}}
	anchors := buildRoutePickupAnchors(routeCtx, existing)
	require.Len(t, anchors, 2)
}
