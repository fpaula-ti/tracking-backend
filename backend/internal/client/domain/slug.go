package domain

import (
	"regexp"
	"strings"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// MaxSlugLength mirrors clients.slug (VARCHAR(60)).
const MaxSlugLength = 60

// NormalizeClientSlug trims the input and lowercases it for validation.
// Does not alter hyphens or content beyond trimming and lowercasing.
func NormalizeClientSlug(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// ValidateClientSlug enforces kebab-case a-z0-9 with single dashes, 2..60 chars.
// Returns the normalized slug or a ValidationError.
func ValidateClientSlug(raw string) (string, error) {
	slug := NormalizeClientSlug(raw)
	if slug == "" {
		return "", &ValidationError{Field: "slug", Rule: "required", Message: "slug is required"}
	}
	if len(slug) < 2 || len(slug) > MaxSlugLength {
		return "", &ValidationError{Field: "slug", Rule: "length", Message: "slug must have 2..60 characters"}
	}
	if !slugPattern.MatchString(slug) {
		return "", &ValidationError{Field: "slug", Rule: "format", Message: "slug must match ^[a-z0-9]+(?:-[a-z0-9]+)*$"}
	}
	return slug, nil
}
