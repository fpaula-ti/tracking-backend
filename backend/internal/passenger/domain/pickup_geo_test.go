package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

func TestIsUsableCoordinate(t *testing.T) {
	assert.False(t, domain.IsUsableCoordinate(0, 0))
	assert.True(t, domain.IsUsableCoordinate(-3.119, -60.021))
	assert.True(t, domain.IsUsableCoordinate(-23.55, -46.63))
}

func TestMinDistanceToAnchorsM(t *testing.T) {
	anchors := []domain.LatLng{{Lat: -3.119, Lng: -60.021}}
	d := domain.MinDistanceToAnchorsM(domain.LatLng{Lat: -23.55, Lng: -46.63}, anchors)
	assert.Greater(t, d, 2_000_000.0)
}
