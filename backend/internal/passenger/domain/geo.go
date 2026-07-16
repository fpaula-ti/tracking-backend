package domain

import "math"

const earthRadiusM = 6371000.0

// LatLng is a WGS84 coordinate pair (RN-07.6, RN-07.7).
type LatLng struct {
	Lat float64
	Lng float64
}

// HaversineMeters returns great-circle distance in meters.
func HaversineMeters(a, b LatLng) float64 {
	φ1 := a.Lat * math.Pi / 180
	φ2 := b.Lat * math.Pi / 180
	Δφ := (b.Lat - a.Lat) * math.Pi / 180
	Δλ := (b.Lng - a.Lng) * math.Pi / 180
	sinΔφ := math.Sin(Δφ / 2)
	sinΔλ := math.Sin(Δλ / 2)
	h := sinΔφ*sinΔφ + math.Cos(φ1)*math.Cos(φ2)*sinΔλ*sinΔλ
	c := 2 * math.Atan2(math.Sqrt(h), math.Sqrt(1-h))
	return earthRadiusM * c
}
