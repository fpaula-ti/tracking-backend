package application

import (
	"strings"
	"unicode/utf8"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

func validatePickupReferenceName(raw string) (string, error) {
	ref := strings.TrimSpace(raw)
	if ref == "" {
		return "", &domain.ValidationError{Field: "reference_name", Rule: "required", Message: "reference_name is required"}
	}
	if utf8.RuneCountInString(ref) > domain.MaxPickupReferenceNameLen {
		return "", &domain.ValidationError{
			Field:   "reference_name",
			Rule:    "max_length",
			Message: "reference_name must be at most 25 characters",
		}
	}
	return ref, nil
}
