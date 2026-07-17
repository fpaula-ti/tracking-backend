package domain

import (
	"math/rand"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHaversine_knownShortDistance(t *testing.T) {
	t.Parallel()
	// ~111 m per 0.001° latitude at equator
	aLat, aLng := -23.5505, -46.6333
	bLat, bLng := -23.5515, -46.6333
	d := Haversine(aLat, aLng, bLat, bLng)
	assert.InDelta(t, 111.0, d, 15.0)
}

func TestHaversine_samePoint(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 0.0, Haversine(-23.5, -46.6, -23.5, -46.6))
}

func TestNearestNeighborOrder_ordersByProximity(t *testing.T) {
	t.Parallel()
	depot := LatLng{Lat: 0, Lng: 0}
	points := []PickupPoint{
		{ID: uuid.New(), Lat: 0.01, Lng: 0},
		{ID: uuid.New(), Lat: 0.005, Lng: 0},
		{ID: uuid.New(), Lat: 0.02, Lng: 0},
	}
	ordered := NearestNeighborOrder(depot, points)
	require.Len(t, ordered, 3)
	assert.InDelta(t, 0.005, ordered[0].Lat, 1e-9)
	assert.InDelta(t, 0.01, ordered[1].Lat, 1e-9)
	assert.InDelta(t, 0.02, ordered[2].Lat, 1e-9)
}

func TestKMeansCluster_assignsAllPoints(t *testing.T) {
	rand.Seed(42)
	points := []PickupPoint{
		{ID: uuid.New(), Lat: -23.55, Lng: -46.63},
		{ID: uuid.New(), Lat: -23.551, Lng: -46.631},
		{ID: uuid.New(), Lat: -23.60, Lng: -46.70},
		{ID: uuid.New(), Lat: -23.601, Lng: -46.701},
	}
	clusters := KMeansCluster(points, 2, 30)
	require.Len(t, clusters, 2)
	total := 0
	for _, c := range clusters {
		total += len(c.Points)
	}
	assert.Equal(t, len(points), total)
}

func TestEstimateFuelImpact_positiveDelta(t *testing.T) {
	t.Parallel()
	litersBefore, litersAfter, litersSaved, confidence := EstimateFuelImpact(100, 80, 10)
	assert.InDelta(t, 10.0, litersBefore, 0.001)
	assert.InDelta(t, 8.0, litersAfter, 0.001)
	assert.InDelta(t, 2.0, litersSaved, 0.001)
	assert.InDelta(t, 20.0, confidence, 0.001)
}

func TestEstimateFuelImpact_negativeDelta(t *testing.T) {
	t.Parallel()
	_, _, litersSaved, _ := EstimateFuelImpact(80, 100, 5)
	assert.InDelta(t, -4.0, litersSaved, 0.001)
}

func TestEstimateFuelImpact_zeroKmPerLiter(t *testing.T) {
	t.Parallel()
	litersBefore, litersAfter, litersSaved, confidence := EstimateFuelImpact(100, 80, 0)
	assert.Equal(t, 0.0, litersBefore)
	assert.Equal(t, 0.0, litersAfter)
	assert.Equal(t, 0.0, litersSaved)
	assert.Equal(t, 0.0, confidence)
}
