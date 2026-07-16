package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestHaversineKm_samePoint(t *testing.T) {
	t.Parallel()
	require.InDelta(t, 0, HaversineKm(-23.55, -46.63, -23.55, -46.63), 0.0001)
}

func TestHaversineKm_knownSegment(t *testing.T) {
	t.Parallel()
	// ~1 km north at equator (approximate sanity check).
	km := HaversineKm(0, 0, 0.009, 0)
	require.InDelta(t, 1.0, km, 0.15)
}

func TestComputeTrailKm_filtersAccuracyAndImpossibleJump(t *testing.T) {
	t.Parallel()
	cfg := DefaultDistanceConfig()
	t0 := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	badAcc := 200.0
	points := []TrailPoint{
		{Lat: -23.550, Lng: -46.630, RecordedAt: t0},
		{Lat: -23.551, Lng: -46.631, RecordedAt: t0.Add(10 * time.Second), AccuracyM: &badAcc},
		{Lat: -23.560, Lng: -46.640, RecordedAt: t0.Add(1 * time.Second)}, // impossible jump
		{Lat: -23.552, Lng: -46.632, RecordedAt: t0.Add(20 * time.Second)},
	}
	km, used, quality := ComputeTrailKm(points, cfg)
	require.Greater(t, km, 0.0)
	require.Equal(t, 2, used)
	require.Equal(t, GpsQualitySparse, quality)
}

func TestComputeTrailKm_goodQuality(t *testing.T) {
	t.Parallel()
	cfg := DefaultDistanceConfig()
	t0 := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	points := make([]TrailPoint, 0, 12)
	for i := 0; i < 12; i++ {
		points = append(points, TrailPoint{
			Lat:        -23.550 + float64(i)*0.0001,
			Lng:        -46.630 + float64(i)*0.0001,
			RecordedAt: t0.Add(time.Duration(i*10) * time.Second),
		})
	}
	_, used, quality := ComputeTrailKm(points, cfg)
	require.Equal(t, 12, used)
	require.Equal(t, GpsQualityGood, quality)
}

func TestComputeTrailKm_empty(t *testing.T) {
	t.Parallel()
	km, used, quality := ComputeTrailKm(nil, DefaultDistanceConfig())
	require.Equal(t, 0.0, km)
	require.Equal(t, 0, used)
	require.Equal(t, GpsQualityUnavailable, quality)
}
