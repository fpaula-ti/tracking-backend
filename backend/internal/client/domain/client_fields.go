package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ParseCNPJDigits validates a CNPJ and returns exactly 14 digits (no punctuation).
func ParseCNPJDigits(raw string) (string, error) {
	d := digitsOnly(raw)
	if len(d) == 0 {
		return "", &ValidationError{Field: "document", Rule: "required", Message: "document is required"}
	}
	if len(d) != 14 {
		return "", &ValidationError{Field: "document", Rule: "invalid", Message: "document must be 14 digits"}
	}
	if err := ValidateCNPJ(d); err != nil {
		return "", err
	}
	return d, nil
}

// ParseCEPDigits validates a Brazilian postal code (CEP) and returns exactly 8 digits.
func ParseCEPDigits(raw string) (string, error) {
	d := digitsOnly(raw)
	if len(d) == 0 {
		return "", &ValidationError{Field: "address_zip", Rule: "required", Message: "address_zip is required"}
	}
	if len(d) != 8 {
		return "", &ValidationError{Field: "address_zip", Rule: "invalid", Message: "address_zip must have 8 digits"}
	}
	return d, nil
}

// ValidateMandatoryClientFields checks obligatory registration and address data for create/update.
// All string inputs must already be trimmed (except document/CEP, which are normalized here).
// Returns normalized CNPJ (14 digits) and CEP (8 digits).
func ValidateMandatoryClientFields(
	name, legalName, document, addressStreet, addressNumber, addressNeighborhood,
	addressCity, addressState, addressZip string,
	lat, lng float64,
) (normalizedDoc, normalizedZip string, err error) {
	if name == "" {
		return "", "", &ValidationError{Field: "name", Rule: "required", Message: "name is required"}
	}
	if utf8.RuneCountInString(name) < 2 {
		return "", "", &ValidationError{Field: "name", Rule: "min_length", Message: "name must have at least 2 characters"}
	}
	if utf8.RuneCountInString(legalName) < 2 {
		return "", "", &ValidationError{Field: "legal_name", Rule: "required", Message: "legal_name is required"}
	}
	doc, err := ParseCNPJDigits(document)
	if err != nil {
		return "", "", err
	}
	if utf8.RuneCountInString(addressStreet) < 2 {
		return "", "", &ValidationError{Field: "address_street", Rule: "required", Message: "address_street is required"}
	}
	if addressNumber == "" {
		return "", "", &ValidationError{Field: "address_number", Rule: "required", Message: "address_number is required"}
	}
	if utf8.RuneCountInString(addressNeighborhood) < 2 {
		return "", "", &ValidationError{Field: "address_neighborhood", Rule: "required", Message: "address_neighborhood is required"}
	}
	if utf8.RuneCountInString(addressCity) < 2 {
		return "", "", &ValidationError{Field: "address_city", Rule: "required", Message: "address_city is required"}
	}
	if err := validateAddressState(addressState); err != nil {
		return "", "", err
	}
	zip, err := ParseCEPDigits(addressZip)
	if err != nil {
		return "", "", err
	}
	if err := validateLatLng(lat, lng); err != nil {
		return "", "", err
	}
	return doc, zip, nil
}
