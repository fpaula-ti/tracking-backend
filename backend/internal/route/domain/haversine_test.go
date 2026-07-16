package domain

import (
	"math"
	"testing"
)

func TestHaversineMeters_knownShortDistance(t *testing.T) {
	// ~111 km apart (1 degree latitude at equator is ~111.32 km)
	a := LatLng{Lat: 0, Lng: 0}
	b := LatLng{Lat: 1, Lng: 0}
	d := HaversineMeters(a, b)
	if math.Abs(d-111195) > 2500 { // tolerance meters
		t.Fatalf("unexpected distance: %v", d)
	}
}

func TestHaversineMeters_samePoint(t *testing.T) {
	p := LatLng{Lat: -23.55, Lng: -46.63}
	if d := HaversineMeters(p, p); d != 0 {
		t.Fatalf("expected 0, got %v", d)
	}
}
