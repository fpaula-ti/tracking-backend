package application

import (
	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

func validateResidentialCoords(lat, lng *float64) error {
	if lat == nil && lng == nil {
		return nil
	}
	if lat == nil || lng == nil {
		return &domain.ValidationError{Field: "residential_lat", Rule: "pair", Message: "residential_lat and residential_lng must both be set or both omitted"}
	}
	if *lat < -90 || *lat > 90 {
		return &domain.ValidationError{Field: "residential_lat", Rule: "range", Message: "residential_lat must be between -90 and 90"}
	}
	if *lng < -180 || *lng > 180 {
		return &domain.ValidationError{Field: "residential_lng", Rule: "range", Message: "residential_lng must be between -180 and 180"}
	}
	return nil
}
