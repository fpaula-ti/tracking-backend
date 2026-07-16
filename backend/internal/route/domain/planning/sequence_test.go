package planning

import (
	"testing"

	"github.com/google/uuid"
)

func TestOrderPickupGroupsNearestNeighbor(t *testing.T) {
	groups := []PickupGroup{
		{Lat: -23.55, Lng: -46.63, PassengerIDs: []uuid.UUID{uuid.New()}},
		{Lat: -23.56, Lng: -46.64, PassengerIDs: []uuid.UUID{uuid.New()}},
		{Lat: -23.57, Lng: -46.65, PassengerIDs: []uuid.UUID{uuid.New()}},
	}
	dist := DistanceMatrix{
		{0, 100, 200},
		{100, 0, 50},
		{200, 50, 0},
	}
	ordered := OrderPickupGroupsNearestNeighbor(groups, -23.5, -46.6, dist)
	if len(ordered) != 3 {
		t.Fatalf("got %d groups", len(ordered))
	}
}

func TestBuildDistanceMatrixFromHaversine(t *testing.T) {
	coords := []struct{ Lat, Lng float64 }{
		{-23.55, -46.63},
		{-23.56, -46.64},
	}
	m := BuildDistanceMatrixFromHaversine(coords)
	if len(m) != 2 || m[0][1] <= 0 {
		t.Fatalf("unexpected matrix: %+v", m)
	}
}
