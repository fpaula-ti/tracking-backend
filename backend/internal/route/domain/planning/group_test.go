package planning

import (
	"testing"

	"github.com/google/uuid"
)

func TestGroupByCoordinates_MergesWithin50m(t *testing.T) {
	base := uuid.New()
	pts := []PassengerPoint{
		{ID: base, Lat: -23.550000, Lng: -46.630000},
		{ID: uuid.New(), Lat: -23.550000, Lng: -46.630400}, // ~44m north
		{ID: uuid.New(), Lat: -23.560000, Lng: -46.640000},
	}
	groups := GroupByCoordinates(pts, 50)
	if len(groups) != 2 {
		t.Fatalf("got %d groups, want 2", len(groups))
	}
	if len(groups[0].PassengerIDs) != 2 {
		t.Fatalf("first group size %d, want 2", len(groups[0].PassengerIDs))
	}
}

func TestGroupByCoordinates_DoesNotMergeBeyond50m(t *testing.T) {
	pts := []PassengerPoint{
		{ID: uuid.New(), Lat: -23.550000, Lng: -46.630000},
		{ID: uuid.New(), Lat: -23.550000, Lng: -46.631000}, // ~111m
	}
	groups := GroupByCoordinates(pts, 50)
	if len(groups) != 2 {
		t.Fatalf("got %d groups, want 2", len(groups))
	}
}
