package domain

import (
	"math"

	"github.com/google/uuid"
)

// MaxPickupDistanceFromRouteAnchorsM limits how far a pickup may be from the route's
// operational anchors (client site, route geometry, existing stops). 80 km covers
// typical metropolitan / inter-municipal shuttle areas without allowing another city.
const MaxPickupDistanceFromRouteAnchorsM = 80_000

// RoutePickupAnchorContext is loaded for pickup coordinate validation (RN-07.2 area).
type RoutePickupAnchorContext struct {
	ClientID        uuid.UUID
	VehicleID       uuid.UUID
	ClientLat       float64
	ClientLng       float64
	EncodedPolyline *string
}

// IsUsableCoordinate rejects null island and invalid WGS84 ranges.
func IsUsableCoordinate(lat, lng float64) bool {
	if math.IsNaN(lat) || math.IsNaN(lng) {
		return false
	}
	if lat == 0 && lng == 0 {
		return false
	}
	return lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180
}

// MinDistanceToAnchorsM returns the shortest great-circle distance to any anchor, or +Inf when empty.
func MinDistanceToAnchorsM(point LatLng, anchors []LatLng) float64 {
	if len(anchors) == 0 {
		return math.Inf(1)
	}
	min := math.MaxFloat64
	for _, a := range anchors {
		d := HaversineMeters(point, a)
		if d < min {
			min = d
		}
	}
	return min
}
