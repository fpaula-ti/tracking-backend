package application

import (
	"regexp"
	"strings"

	"github.com/FlavioVilaca/tracking/internal/driver/domain"
)

var yearMonthRe = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

// ValidateBaseCoordinates enforces both-or-neither and ranges (dados-gestao-motoristas.md application rules).
func ValidateBaseCoordinates(baseLat, baseLng *float64) error {
	if (baseLat == nil) != (baseLng == nil) {
		return &domain.ValidationError{Field: "base_lat", Rule: "pair", Message: "base_lat and base_lng must both be set or both omitted"}
	}
	if baseLat == nil {
		return nil
	}
	if *baseLat < -90 || *baseLat > 90 {
		return &domain.ValidationError{Field: "base_lat", Rule: "range", Message: "base_lat must be between -90 and 90"}
	}
	if *baseLng < -180 || *baseLng > 180 {
		return &domain.ValidationError{Field: "base_lng", Rule: "range", Message: "base_lng must be between -180 and 180"}
	}
	return nil
}

// ValidateYearMonthFormat checks YYYY-MM against the same regex as the DB CHECK.
func ValidateYearMonthFormat(ym string) error {
	if !yearMonthRe.MatchString(strings.TrimSpace(ym)) {
		return &domain.ValidationError{Field: "year_month", Rule: "format", Message: "year_month must match YYYY-MM"}
	}
	return nil
}
