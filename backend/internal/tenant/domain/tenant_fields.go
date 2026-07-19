package domain

import (
	"strings"
	"unicode/utf8"
)

func fieldDigitsOnly(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ParseCNPJDigits validates a CNPJ and returns exactly 14 digits (no punctuation).
func ParseCNPJDigits(raw string) (string, error) {
	d := fieldDigitsOnly(raw)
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

// ValidateMandatoryTenantFields checks destination and cadastro fields for create (RN-01.14).
// Returns normalized CNPJ (14 digits).
func ValidateMandatoryTenantFields(
	name, legalName, document, destinationAddress string,
	destinationLat, destinationLng float64,
) (normalizedDoc string, err error) {
	if name == "" {
		return "", &ValidationError{Field: "name", Rule: "required", Message: "name is required"}
	}
	if utf8.RuneCountInString(name) < 2 {
		return "", &ValidationError{Field: "name", Rule: "min_length", Message: "name must have at least 2 characters"}
	}
	if utf8.RuneCountInString(legalName) < 2 {
		return "", &ValidationError{Field: "legal_name", Rule: "required", Message: "legal_name is required"}
	}
	doc, err := ParseCNPJDigits(document)
	if err != nil {
		return "", err
	}
	if err := validateDestinationAddress(destinationAddress); err != nil {
		return "", err
	}
	if err := validateDestinationLatLng(destinationLat, destinationLng); err != nil {
		return "", err
	}
	return doc, nil
}

// ValidateTenantDestinationUpdate validates destination fields on update (no document).
func ValidateTenantDestinationUpdate(
	name, legalName, destinationAddress string,
	destinationLat, destinationLng float64,
) error {
	if name == "" {
		return &ValidationError{Field: "name", Rule: "required", Message: "name is required"}
	}
	if utf8.RuneCountInString(name) < 2 {
		return &ValidationError{Field: "name", Rule: "min_length", Message: "name must have at least 2 characters"}
	}
	if utf8.RuneCountInString(legalName) < 2 {
		return &ValidationError{Field: "legal_name", Rule: "required", Message: "legal_name is required"}
	}
	if err := validateDestinationAddress(destinationAddress); err != nil {
		return err
	}
	return validateDestinationLatLng(destinationLat, destinationLng)
}

func validateDestinationAddress(address string) error {
	addr := strings.TrimSpace(address)
	if utf8.RuneCountInString(addr) < 2 {
		return &ValidationError{Field: "destination_address", Rule: "required", Message: "destination_address is required"}
	}
	return nil
}

func validateDestinationLatLng(lat, lng float64) error {
	if lat < -90 || lat > 90 {
		return &ValidationError{Field: "destination_lat", Rule: "range", Message: "destination_lat must be between -90 and 90"}
	}
	if lng < -180 || lng > 180 {
		return &ValidationError{Field: "destination_lng", Rule: "range", Message: "destination_lng must be between -180 and 180"}
	}
	return nil
}
