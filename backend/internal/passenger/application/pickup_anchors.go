package application

import (
	"strings"

	polyline "github.com/twpayne/go-polyline"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

func buildRoutePickupAnchors(routeCtx *domain.RoutePickupAnchorContext, existing []domain.PickupPoint) []domain.LatLng {
	var anchors []domain.LatLng
	if domain.IsUsableCoordinate(routeCtx.ClientLat, routeCtx.ClientLng) {
		anchors = append(anchors, domain.LatLng{Lat: routeCtx.ClientLat, Lng: routeCtx.ClientLng})
	}
	for _, p := range existing {
		if domain.IsUsableCoordinate(p.Lat, p.Lng) {
			anchors = append(anchors, domain.LatLng{Lat: p.Lat, Lng: p.Lng})
		}
	}
	if routeCtx.EncodedPolyline != nil {
		anchors = append(anchors, decodePolylineAnchorPoints(*routeCtx.EncodedPolyline)...)
	}
	return anchors
}

func decodePolylineAnchorPoints(encoded string) []domain.LatLng {
	enc := strings.TrimSpace(encoded)
	if enc == "" || enc == "haversine_stub" {
		return nil
	}
	coords, _, err := polyline.DecodeCoords([]byte(enc))
	if err != nil || len(coords) < 1 {
		return nil
	}
	out := make([]domain.LatLng, 0, len(coords))
	for _, c := range coords {
		if len(c) < 2 {
			continue
		}
		lat, lng := c[0], c[1]
		if domain.IsUsableCoordinate(lat, lng) {
			out = append(out, domain.LatLng{Lat: lat, Lng: lng})
		}
	}
	return out
}

func validatePickupWithinRouteArea(lat, lng float64, anchors []domain.LatLng) error {
	if !domain.IsUsableCoordinate(lat, lng) {
		return &domain.ValidationError{
			Field:   "lat",
			Rule:    "coordinates",
			Message: "inform valid coordinates on the route (0,0 is not allowed)",
		}
	}
	if len(anchors) == 0 {
		return nil
	}
	point := domain.LatLng{Lat: lat, Lng: lng}
	d := domain.MinDistanceToAnchorsM(point, anchors)
	maxM := float64(domain.MaxPickupDistanceFromRouteAnchorsM)
	if d > maxM {
		return &domain.PickupOutsideRouteAreaError{DistanceM: d, MaximumM: maxM}
	}
	return nil
}
