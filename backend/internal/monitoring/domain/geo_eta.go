package domain

import (
	"math"
	"time"

	polyline "github.com/twpayne/go-polyline"
)

const MinSpeedForETAKmh = 1.0

// HaversineKm returns great-circle distance in kilometers between two lat/lng points (WGS84).
func HaversineKm(lat1, lng1, lat2, lng2 float64) float64 {
	const earthKm = 6371.0
	dLat := (lat2 - lat1) * math.Pi / 180
	dLng := (lng2 - lng1) * math.Pi / 180
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*math.Pi/180)*math.Cos(lat2*math.Pi/180)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return earthKm * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

// RemainingKmAlongDecodedPolyline projects current position onto the polyline vertex chain
// and sums edge lengths from nearest vertex onward (MVP heuristic; no perpendicular snap).
func RemainingKmAlongDecodedPolyline(lat, lng float64, path [][]float64) float64 {
	if len(path) < 2 {
		return 0
	}
	bestIdx := 0
	bestDist := HaversineKm(lat, lng, path[0][0], path[0][1])
	for i := 1; i < len(path); i++ {
		d := HaversineKm(lat, lng, path[i][0], path[i][1])
		if d < bestDist {
			bestDist = d
			bestIdx = i
		}
	}
	var sum float64
	for i := bestIdx; i < len(path)-1; i++ {
		sum += HaversineKm(path[i][0], path[i][1], path[i+1][0], path[i+1][1])
	}
	return sum
}

// RemainingKmAlongEncodedGooglePolyline parses encoded polyline; returns (_, false) on invalid empties/stub.
func RemainingKmAlongEncodedGooglePolyline(lat, lng float64, encoded string) (float64, bool) {
	if encoded == "" || encoded == "haversine_stub" {
		return 0, false
	}
	coords, _, err := polyline.DecodeCoords([]byte(encoded))
	if err != nil || len(coords) < 2 {
		return 0, false
	}
	return RemainingKmAlongDecodedPolyline(lat, lng, coords), true
}

// EstimatedETAUTC computes now + duration from remainingKm / speedkmh.
func EstimatedETAUTC(nowUTC time.Time, remainingKm float64, speedKmh *float64) *time.Time {
	if speedKmh == nil || *speedKmh < MinSpeedForETAKmh {
		return nil
	}
	hours := remainingKm / *speedKmh
	if math.IsNaN(hours) || math.IsInf(hours, 0) || hours < 0 {
		return nil
	}
	out := nowUTC.Add(time.Duration(float64(time.Hour) * hours))
	return &out
}

// OperationalDeadlineUTC builds instant for route arrival_deadline on operational_date at tenant TZ, returns UTC.
func OperationalDeadlineUTC(operationalDateYYYYMMDD string, hh, mm, ss int, tzName string) (time.Time, error) {
	loc := time.UTC
	if tzName != "" {
		l, err := time.LoadLocation(tzName)
		if err == nil {
			loc = l
		}
	}
	d, err := time.ParseInLocation("2006-01-02", operationalDateYYYYMMDD, loc)
	if err != nil {
		return time.Time{}, err
	}
	return time.Date(d.Year(), d.Month(), d.Day(), hh, mm, ss, 0, loc).UTC(), nil
}
