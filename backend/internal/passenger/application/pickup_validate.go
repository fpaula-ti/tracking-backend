package application

import (
	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

func validatePickupSequenceMinDistance(ordered []domain.PickupPoint, minM int) error {
	if minM <= 0 || len(ordered) < 2 {
		return nil
	}
	for i := 1; i < len(ordered); i++ {
		a := domain.LatLng{Lat: ordered[i-1].Lat, Lng: ordered[i-1].Lng}
		b := domain.LatLng{Lat: ordered[i].Lat, Lng: ordered[i].Lng}
		d := domain.HaversineMeters(a, b)
		if d < float64(minM) {
			return &domain.PickupTooCloseError{DistanceM: d, MinimumM: minM}
		}
	}
	return nil
}

func appendPickupMinDistanceToLast(existing []domain.PickupPoint, newLat, newLng float64, minM int) error {
	if minM <= 0 || len(existing) == 0 {
		return nil
	}
	last := existing[len(existing)-1]
	a := domain.LatLng{Lat: last.Lat, Lng: last.Lng}
	b := domain.LatLng{Lat: newLat, Lng: newLng}
	d := domain.HaversineMeters(a, b)
	if d < float64(minM) {
		return &domain.PickupTooCloseError{DistanceM: d, MinimumM: minM}
	}
	return nil
}
