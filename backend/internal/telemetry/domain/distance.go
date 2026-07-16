package domain

import (
	"math"
	"time"
)

const (
	AlgorithmVersionHaversineV1 = "haversine-v1"
	DefaultMaxAccuracyM         = 100.0
	DefaultMaxImpliedSpeedKmh   = 150.0
	MinPointsGoodQuality        = 10
)

// TrailPoint is one GPS reading used for distance aggregation.
type TrailPoint struct {
	Lat        float64
	Lng        float64
	RecordedAt time.Time
	AccuracyM  *float64
}

// DistanceConfig tunes trail filtering and quality classification.
type DistanceConfig struct {
	MaxAccuracyM       float64
	MaxImpliedSpeedKmh float64
	MinPointsGood      int
}

func DefaultDistanceConfig() DistanceConfig {
	return DistanceConfig{
		MaxAccuracyM:       DefaultMaxAccuracyM,
		MaxImpliedSpeedKmh: DefaultMaxImpliedSpeedKmh,
		MinPointsGood:      MinPointsGoodQuality,
	}
}

// HaversineKm returns great-circle distance in kilometers between two WGS84 points.
func HaversineKm(lat1, lng1, lat2, lng2 float64) float64 {
	const earthRadiusKm = 6371.0
	rad := math.Pi / 180
	dLat := (lat2 - lat1) * rad
	dLng := (lng2 - lng1) * rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadiusKm * c
}

// ComputeTrailKm sums filtered segment distances and returns km, used point count, and quality.
func ComputeTrailKm(points []TrailPoint, cfg DistanceConfig) (km float64, usedPoints int, quality GpsQuality) {
	filtered := filterTrailPoints(points, cfg)
	if len(filtered) == 0 {
		return 0, 0, GpsQualityUnavailable
	}
	if len(filtered) == 1 {
		return 0, 1, GpsQualityUnavailable
	}
	for i := 1; i < len(filtered); i++ {
		prev := filtered[i-1]
		cur := filtered[i]
		km += HaversineKm(prev.Lat, prev.Lng, cur.Lat, cur.Lng)
	}
	usedPoints = len(filtered)
	quality = classifyQuality(usedPoints, cfg.MinPointsGood)
	return km, usedPoints, quality
}

func filterTrailPoints(points []TrailPoint, cfg DistanceConfig) []TrailPoint {
	if len(points) == 0 {
		return nil
	}
	out := make([]TrailPoint, 0, len(points))
	for _, p := range points {
		if p.AccuracyM != nil && *p.AccuracyM > cfg.MaxAccuracyM {
			continue
		}
		if len(out) == 0 {
			out = append(out, p)
			continue
		}
		prev := out[len(out)-1]
		segKm := HaversineKm(prev.Lat, prev.Lng, p.Lat, p.Lng)
		dt := p.RecordedAt.Sub(prev.RecordedAt)
		if dt <= 0 {
			continue
		}
		hours := dt.Hours()
		if hours > 0 {
			implied := segKm / hours
			if implied > cfg.MaxImpliedSpeedKmh {
				continue
			}
		}
		out = append(out, p)
	}
	return out
}

func classifyQuality(pointCount, minGood int) GpsQuality {
	if pointCount >= minGood {
		return GpsQualityGood
	}
	if pointCount >= 2 {
		return GpsQualitySparse
	}
	return GpsQualityUnavailable
}
