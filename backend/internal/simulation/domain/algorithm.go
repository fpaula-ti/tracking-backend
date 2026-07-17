package domain

import (
	"math"
	"math/rand"

	"github.com/google/uuid"
)

const earthRadiusM = 6371000.0

// LatLng is a WGS84 coordinate pair used by simulation algorithms.
type LatLng struct {
	Lat float64
	Lng float64
}

// PickupPoint is a boarding stop used in clustering and ordering.
type PickupPoint struct {
	ID  uuid.UUID
	Lat float64
	Lng float64
}

// Cluster groups pickup points assigned to one proposed route.
type Cluster struct {
	Centroid LatLng
	Points   []PickupPoint
}

// Haversine returns great-circle distance in meters between two WGS84 points.
func Haversine(aLat, aLng, bLat, bLng float64) float64 {
	return HaversineLatLng(LatLng{Lat: aLat, Lng: aLng}, LatLng{Lat: bLat, Lng: bLng})
}

func HaversineLatLng(a, b LatLng) float64 {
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

// KMeansCluster partitions pickup points into k geographic clusters (RN-14.5).
func KMeansCluster(points []PickupPoint, k, maxIter int) []Cluster {
	if k <= 0 || len(points) == 0 {
		return nil
	}
	if k > len(points) {
		k = len(points)
	}
	if maxIter <= 0 {
		maxIter = 20
	}

	centroids := make([]LatLng, k)
	perm := rand.Perm(len(points))
	for i := 0; i < k; i++ {
		p := points[perm[i]]
		centroids[i] = LatLng{Lat: p.Lat, Lng: p.Lng}
	}

	assignments := make([]int, len(points))
	for iter := 0; iter < maxIter; iter++ {
		changed := false
		for i, p := range points {
			nearest := 0
			best := HaversineLatLng(centroids[0], LatLng{Lat: p.Lat, Lng: p.Lng})
			for c := 1; c < k; c++ {
				d := HaversineLatLng(centroids[c], LatLng{Lat: p.Lat, Lng: p.Lng})
				if d < best {
					best = d
					nearest = c
				}
			}
			if assignments[i] != nearest {
				changed = true
				assignments[i] = nearest
			}
		}
		if !changed {
			break
		}

		sumsLat := make([]float64, k)
		sumsLng := make([]float64, k)
		counts := make([]int, k)
		for i, p := range points {
			c := assignments[i]
			sumsLat[c] += p.Lat
			sumsLng[c] += p.Lng
			counts[c]++
		}
		for c := 0; c < k; c++ {
			if counts[c] == 0 {
				p := points[rand.Intn(len(points))]
				centroids[c] = LatLng{Lat: p.Lat, Lng: p.Lng}
				continue
			}
			centroids[c] = LatLng{
				Lat: sumsLat[c] / float64(counts[c]),
				Lng: sumsLng[c] / float64(counts[c]),
			}
		}
	}

	clusters := make([]Cluster, k)
	for i, p := range points {
		c := assignments[i]
		clusters[c].Points = append(clusters[c].Points, p)
	}
	for i := range clusters {
		if len(clusters[i].Points) == 0 {
			continue
		}
		var sumLat, sumLng float64
		for _, p := range clusters[i].Points {
			sumLat += p.Lat
			sumLng += p.Lng
		}
		n := float64(len(clusters[i].Points))
		clusters[i].Centroid = LatLng{Lat: sumLat / n, Lng: sumLng / n}
	}
	return clusters
}

// NearestNeighborOrder greedily orders stops from depot (RN-14.5).
func NearestNeighborOrder(depot LatLng, points []PickupPoint) []PickupPoint {
	remaining := append([]PickupPoint(nil), points...)
	ordered := make([]PickupPoint, 0, len(points))
	current := depot
	for len(remaining) > 0 {
		bestIdx := 0
		bestDist := HaversineLatLng(current, LatLng{Lat: remaining[0].Lat, Lng: remaining[0].Lng})
		for i := 1; i < len(remaining); i++ {
			d := HaversineLatLng(current, LatLng{Lat: remaining[i].Lat, Lng: remaining[i].Lng})
			if d < bestDist {
				bestDist = d
				bestIdx = i
			}
		}
		chosen := remaining[bestIdx]
		ordered = append(ordered, chosen)
		current = LatLng{Lat: chosen.Lat, Lng: chosen.Lng}
		remaining = append(remaining[:bestIdx], remaining[bestIdx+1:]...)
	}
	return ordered
}

// EstimateFuelImpact computes liters before/after and confidence interval (RN-14.4, RN-14.1).
func EstimateFuelImpact(kmBefore, kmAfter, kmPerLiter float64) (litersBefore, litersAfter, litersSaved, confidencePct float64) {
	if kmPerLiter <= 0 {
		return 0, 0, 0, 0
	}
	litersBefore = kmBefore / kmPerLiter
	litersAfter = kmAfter / kmPerLiter
	litersSaved = litersBefore - litersAfter
	confidencePct = 20.0
	return litersBefore, litersAfter, litersSaved, confidencePct
}
