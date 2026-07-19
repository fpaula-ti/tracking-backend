package domain

import (
	"regexp"
	"strings"
)

var nonCarrierSlug = regexp.MustCompile(`[^a-z0-9-]+`)

// CarrierSlug derives the internal_code prefix from carrier name (RN-08.10).
func CarrierSlug(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = strings.ReplaceAll(s, " ", "-")
	s = nonCarrierSlug.ReplaceAllString(s, "")
	s = strings.Trim(s, "-")
	if s == "" {
		return "carrier"
	}
	if len(s) > 40 {
		s = s[:40]
		s = strings.TrimRight(s, "-")
	}
	return s
}
