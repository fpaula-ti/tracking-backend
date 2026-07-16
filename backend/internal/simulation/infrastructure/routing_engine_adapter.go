package infrastructure

import (
	"context"

	routedomain "github.com/FlavioVilaca/tracking/internal/route/domain"
	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

// RoutingEngineAdapter adapts M08 RoutingEngine to simulation domain port.
type RoutingEngineAdapter struct {
	inner routedomain.RoutingEngine
}

func NewRoutingEngineAdapter(inner routedomain.RoutingEngine) *RoutingEngineAdapter {
	return &RoutingEngineAdapter{inner: inner}
}

func (a *RoutingEngineAdapter) RouteGeometry(ctx context.Context, ordered []domain.LatLng) (string, float64, float64, error) {
	if a == nil || a.inner == nil {
		return "", 0, 0, nil
	}
	points := make([]routedomain.LatLng, len(ordered))
	for i, p := range ordered {
		points[i] = routedomain.LatLng{Lat: p.Lat, Lng: p.Lng}
	}
	res, err := a.inner.Route(ctx, points)
	if err != nil {
		return "", 0, 0, err
	}
	return res.EncodedPolyline, res.DistanceKm, float64(res.DurationMin), nil
}
