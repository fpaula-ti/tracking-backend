package domain_test

import (
	"math"
	"testing"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

func TestHaversineMeters_knownShortDistance(t *testing.T) {
	// ~1 km apart in São Paulo region (approximate)
	a := domain.LatLng{Lat: -23.5505, Lng: -46.6333}
	b := domain.LatLng{Lat: -23.5590, Lng: -46.6333}
	d := domain.HaversineMeters(a, b)
	if d < 900 || d > 1100 {
		t.Fatalf("expected ~1000m, got %.1f", d)
	}
}

func TestHaversineMeters_samePointZero(t *testing.T) {
	a := domain.LatLng{Lat: 10, Lng: 20}
	if d := domain.HaversineMeters(a, a); d > 0.01 {
		t.Fatalf("expected ~0, got %.4f", d)
	}
}

func TestHaversineMeters_symmetry(t *testing.T) {
	a := domain.LatLng{Lat: -22.9, Lng: -43.2}
	b := domain.LatLng{Lat: -23.0, Lng: -43.3}
	d1 := domain.HaversineMeters(a, b)
	d2 := domain.HaversineMeters(b, a)
	if math.Abs(d1-d2) > 0.001 {
		t.Fatalf("asymmetric distance: %.6f vs %.6f", d1, d2)
	}
}
