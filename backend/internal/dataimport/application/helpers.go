package application

import (
	"fmt"
	"strings"

	"github.com/FlavioVilaca/tracking/internal/dataimport/domain"
)

func validateRowsLimit(field string, rowsLen int) error {
	if rowsLen == 0 {
		return &domain.ValidationError{Field: field, Rule: "required", Message: field + " must not be empty"}
	}
	if rowsLen > domain.MaxRowsPerRequest {
		return &domain.ValidationError{
			Field:   field,
			Rule:    "max_items",
			Message: fmt.Sprintf("%s must have at most %d items", field, domain.MaxRowsPerRequest),
		}
	}
	return nil
}

func duplicateKey(raw *string) string {
	if raw == nil {
		return ""
	}
	v := strings.TrimSpace(*raw)
	if v == "" {
		return ""
	}
	digits := domain.DigitsOnly(v)
	if digits != "" {
		return digits
	}
	return strings.ToLower(v)
}

func duplicateKeyFromString(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" {
		return ""
	}
	digits := domain.DigitsOnly(v)
	if digits != "" {
		return digits
	}
	return strings.ToLower(v)
}

func trimPtr(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	return &t
}
