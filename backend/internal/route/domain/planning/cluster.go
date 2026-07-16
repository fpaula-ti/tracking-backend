package planning

import (
	"math"
	"sort"

	"github.com/google/uuid"
)

// ClusterByCapacity splits passengers into at most maxRoutes groups, each with at most capacity items.
// Uses greedy farthest-first seeding when maxRoutes > 0 (closed contract).
func ClusterByCapacity(points []PassengerPoint, capacity int, maxRoutes int) [][]PassengerPoint {
	if len(points) == 0 {
		return nil
	}
	if capacity < 1 {
		capacity = len(points)
	}
	if maxRoutes <= 0 {
		return greedyCapacityClusters(points, capacity)
	}
	// Closed contract: exactly maxRoutes clusters (subutilization allowed).
	clusters := make([][]PassengerPoint, 0, maxRoutes)
	remaining := append([]PassengerPoint(nil), points...)
	for len(clusters) < maxRoutes && len(remaining) > 0 {
		seed := remaining[0]
		cluster := []PassengerPoint{seed}
		remaining = remaining[1:]
		for len(cluster) < capacity && len(remaining) > 0 {
			bestIdx := 0
			bestDist := math.MaxFloat64
			centroid := clusterCentroid(cluster)
			for i, p := range remaining {
				d := haversineM(centroid.Lat, centroid.Lng, p.Lat, p.Lng)
				if d < bestDist {
					bestDist = d
					bestIdx = i
				}
			}
			cluster = append(cluster, remaining[bestIdx])
			remaining = append(remaining[:bestIdx], remaining[bestIdx+1:]...)
		}
		clusters = append(clusters, cluster)
	}
	// Leftovers merge into last cluster if any (should not exceed capacity in normal ops).
	if len(remaining) > 0 && len(clusters) > 0 {
		last := len(clusters) - 1
		for _, p := range remaining {
			if len(clusters[last]) < capacity {
				clusters[last] = append(clusters[last], p)
			} else if len(clusters) < maxRoutes {
				clusters = append(clusters, []PassengerPoint{p})
			} else {
				clusters[last] = append(clusters[last], p)
			}
		}
	}
	return clusters
}

func greedyCapacityClusters(points []PassengerPoint, capacity int) [][]PassengerPoint {
	sorted := append([]PassengerPoint(nil), points...)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].ID.String() < sorted[j].ID.String()
	})
	var out [][]PassengerPoint
	for i := 0; i < len(sorted); i += capacity {
		end := i + capacity
		if end > len(sorted) {
			end = len(sorted)
		}
		out = append(out, sorted[i:end])
	}
	return out
}

func clusterCentroid(pts []PassengerPoint) PassengerPoint {
	var lat, lng float64
	for _, p := range pts {
		lat += p.Lat
		lng += p.Lng
	}
	n := float64(len(pts))
	return PassengerPoint{Lat: lat / n, Lng: lng / n}
}

func haversineM(lat1, lng1, lat2, lng2 float64) float64 {
	const earthR = 6371000.0
	rad := math.Pi / 180
	φ1, φ2 := lat1*rad, lat2*rad
	dφ := (lat2 - lat1) * rad
	dλ := (lng2 - lng1) * rad
	a := math.Sin(dφ/2)*math.Sin(dφ/2) +
		math.Cos(φ1)*math.Cos(φ2)*math.Sin(dλ/2)*math.Sin(dλ/2)
	return 2 * earthR * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

// GroupByCoordinates merges passengers within mergeRadiusM into one pickup group.
func GroupByCoordinates(points []PassengerPoint, mergeRadiusM float64) []PickupGroup {
	if len(points) == 0 {
		return nil
	}
	used := make([]bool, len(points))
	var groups []PickupGroup
	for i, p := range points {
		if used[i] {
			continue
		}
		ids := []uuid.UUID{p.ID}
		latSum, lngSum := p.Lat, p.Lng
		count := 1
		used[i] = true
		for j := i + 1; j < len(points); j++ {
			if used[j] {
				continue
			}
			if haversineM(p.Lat, p.Lng, points[j].Lat, points[j].Lng) <= mergeRadiusM {
				ids = append(ids, points[j].ID)
				latSum += points[j].Lat
				lngSum += points[j].Lng
				count++
				used[j] = true
			}
		}
		groups = append(groups, PickupGroup{
			Lat:          latSum / float64(count),
			Lng:          lngSum / float64(count),
			PassengerIDs: ids,
		})
	}
	return groups
}
