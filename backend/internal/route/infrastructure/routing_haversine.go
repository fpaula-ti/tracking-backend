package infrastructure

import (
	"context"
	"fmt"
	"math"

	gpoly "github.com/twpayne/go-polyline"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// HaversineRoutingEngine is a deterministic stand-in for OSRM/Valhalla (module 08 — geometria).
// It sums great-circle segment distances and derives duration from an average speed assumption.
type HaversineRoutingEngine struct {
	// AvgSpeedKmh is average driving speed used when converting distance to minutes (default 40).
	AvgSpeedKmh float64
}

func (e HaversineRoutingEngine) speed() float64 {
	if e.AvgSpeedKmh <= 0 {
		return 40
	}
	return e.AvgSpeedKmh
}

// Route implements domain.RoutingEngine.
func (e HaversineRoutingEngine) Route(_ context.Context, points []domain.LatLng) (domain.RouteGeometryResult, error) {
	if len(points) < 2 {
		return domain.RouteGeometryResult{}, fmt.Errorf("need at least two coordinates")
	}
	var meters float64
	for i := 0; i < len(points)-1; i++ {
		meters += domain.HaversineMeters(points[i], points[i+1])
	}
	distanceKm := math.Round(meters/1000.0*1000) / 1000
	sp := e.speed()
	durationMin := int(math.Ceil(distanceKm / sp * 60))
	if durationMin < 1 {
		durationMin = 1
	}
	coords := make([][]float64, len(points))
	for i, p := range points {
		coords[i] = []float64{p.Lat, p.Lng}
	}
	encoded := string(gpoly.EncodeCoords(coords))
	if encoded == "" {
		return domain.RouteGeometryResult{}, fmt.Errorf("encode polyline: empty result")
	}
	return domain.RouteGeometryResult{
		EncodedPolyline: encoded,
		DistanceKm:      distanceKm,
		DurationMin:     durationMin,
		Engine:          domain.RoutingEngineHaversine,
	}, nil
}
