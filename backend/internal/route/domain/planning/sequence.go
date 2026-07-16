package planning

// DistanceMatrix provides durations or distances between point indices (0..n-1).
type DistanceMatrix [][]float64

// OrderPickupGroupsNearestNeighbor orders pickup groups; factory is appended last by caller.
func OrderPickupGroupsNearestNeighbor(groups []PickupGroup, factoryLat, factoryLng float64, dist DistanceMatrix) []PickupGroup {
	if len(groups) <= 1 {
		return groups
	}
	n := len(groups)
	visited := make([]bool, n)
	ordered := make([]PickupGroup, 0, n)
	current := 0
	visited[current] = true
	ordered = append(ordered, groups[current])
	for len(ordered) < n {
		best := -1
		bestD := -1.0
		for j := 0; j < n; j++ {
			if visited[j] {
				continue
			}
			d := dist[current][j]
			if best == -1 || d < bestD {
				best = j
				bestD = d
			}
		}
		if best == -1 {
			break
		}
		visited[best] = true
		ordered = append(ordered, groups[best])
		current = best
	}
	_ = factoryLat
	_ = factoryLng
	return ordered
}

// BuildDistanceMatrixFromHaversine builds a symmetric matrix from coordinates (fallback for tests).
func BuildDistanceMatrixFromHaversine(coords []struct{ Lat, Lng float64 }) DistanceMatrix {
	n := len(coords)
	m := make(DistanceMatrix, n)
	for i := range m {
		m[i] = make([]float64, n)
		for j := range m[i] {
			if i == j {
				continue
			}
			m[i][j] = haversineM(coords[i].Lat, coords[i].Lng, coords[j].Lat, coords[j].Lng)
		}
	}
	return m
}
