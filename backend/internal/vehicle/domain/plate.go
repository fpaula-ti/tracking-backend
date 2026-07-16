package domain

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	rePlateOld      = regexp.MustCompile(`^[A-Z]{3}\d{4}$`)
	rePlateMercosul = regexp.MustCompile(`^[A-Z]{3}\d[A-Z]\d{2}$`)
)

// NormalizeLicensePlate strips non-alphanumeric characters and uppercases (skill §8).
func NormalizeLicensePlate(s string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ValidateLicensePlate returns nil if the normalized plate matches old or Mercosul format.
func ValidateLicensePlate(normalized string) error {
	if normalized == "" {
		return &ValidationError{Field: "license_plate", Rule: "required", Message: "license_plate is required"}
	}
	if len(normalized) != 7 {
		return &ValidationError{Field: "license_plate", Rule: "format", Message: "license_plate must be valid Brazilian format (old or Mercosul)"}
	}
	if rePlateOld.MatchString(normalized) || rePlateMercosul.MatchString(normalized) {
		return nil
	}
	return &ValidationError{Field: "license_plate", Rule: "format", Message: "license_plate must be valid Brazilian format (old or Mercosul)"}
}
