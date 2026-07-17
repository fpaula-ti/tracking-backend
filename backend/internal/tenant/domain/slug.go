package domain

import (
	"regexp"
	"strings"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// MaxSlugLength mirrors tenants.slug (VARCHAR(60)).
const MaxSlugLength = 60

// NormalizeTenantSlug trims the input and lowercases it for validation.
func NormalizeTenantSlug(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// ValidateTenantSlug enforces kebab-case a-z0-9 with single dashes, 2..60 chars.
func ValidateTenantSlug(raw string) (string, error) {
	slug := NormalizeTenantSlug(raw)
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
