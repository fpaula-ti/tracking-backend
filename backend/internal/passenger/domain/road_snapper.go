package domain

import "context"

// RoadSnapResult is the outcome of projecting a map click onto the road network.
type RoadSnapResult struct {
	Lat       float64
	Lng       float64
	DistanceM float64
}

// RoadSnapper projects WGS84 coordinates onto the drivable road network (RN-07.12).
type RoadSnapper interface {
	NearestOnRoad(ctx context.Context, lat, lng float64) (RoadSnapResult, error)
}
