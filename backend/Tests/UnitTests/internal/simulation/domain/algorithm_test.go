package domain_test

import (
	"math/rand"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

func TestHaversine_knownShortDistance(t *testing.T) {
	t.Parallel()
	aLat, aLng := -23.5505, -46.6333
	bLat, bLng := -23.5515, -46.6333
	d := domain.Haversine(aLat, aLng, bLat, bLng)
	assert.InDelta(t, 111.0, d, 15.0)
}

func TestHaversine_samePoint(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 0.0, domain.Haversine(-23.5, -46.6, -23.5, -46.6))
}

func TestNearestNeighborOrder_ordersByProximity(t *testing.T) {
	t.Parallel()
	depot := domain.LatLng{Lat: 0, Lng: 0}
	points := []domain.PickupPoint{
		{ID: uuid.New(), Lat: 0.01, Lng: 0},
		{ID: uuid.New(), Lat: 0.005, Lng: 0},
		{ID: uuid.New(), Lat: 0.02, Lng: 0},
	}
	ordered := domain.NearestNeighborOrder(depot, points)
	require.Len(t, ordered, 3)
	assert.InDelta(t, 0.005, ordered[0].Lat, 1e-9)
	assert.InDelta(t, 0.01, ordered[1].Lat, 1e-9)
	assert.InDelta(t, 0.02, ordered[2].Lat, 1e-9)
}

func TestKMeansCluster_assignsAllPoints(t *testing.T) {
	rand.Seed(42)
	points := []domain.PickupPoint{
		{ID: uuid.New(), Lat: -23.55, Lng: -46.63},
		{ID: uuid.New(), Lat: -23.551, Lng: -46.631},
		{ID: uuid.New(), Lat: -23.60, Lng: -46.70},
		{ID: uuid.New(), Lat: -23.601, Lng: -46.701},
	}
	clusters := domain.KMeansCluster(points, 2, 30)
	require.Len(t, clusters, 2)
	total := 0
	for _, c := range clusters {
		total += len(c.Points)
	}
	assert.Equal(t, len(points), total)
}

func TestComputeDeltaKmMetrics_positiveDelta(t *testing.T) {
	t.Parallel()
	delta, floor, ceiling := domain.ComputeDeltaKmMetrics(100, 80, 0.7, 1.0)
	assert.InDelta(t, 20.0, delta, 0.001)
	assert.InDelta(t, 14.0, floor, 0.001)
	assert.InDelta(t, 20.0, ceiling, 0.001)
}

func TestComputeDeltaKmMetrics_negativeDelta(t *testing.T) {
	t.Parallel()
	delta, floor, ceiling := domain.ComputeDeltaKmMetrics(80, 100, 0.7, 1.0)
	assert.InDelta(t, -20.0, delta, 0.001)
	assert.Equal(t, 0.0, floor)
	assert.Equal(t, 0.0, ceiling)
}

func TestComputeDeltaKmMetrics_defaultFactors(t *testing.T) {
	t.Parallel()
	delta, floor, ceiling := domain.ComputeDeltaKmMetrics(100, 80, 0, 0)
	assert.InDelta(t, 20.0, delta, 0.001)
	assert.InDelta(t, 14.0, floor, 0.001)
	assert.InDelta(t, 20.0, ceiling, 0.001)
}
