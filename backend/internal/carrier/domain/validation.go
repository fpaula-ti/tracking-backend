package domain

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/shopspring/decimal"

	tenantdomain "github.com/FlavioVilaca/tracking/internal/tenant/domain"
)

var emailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

const defaultCurrency = "BRL"

// ParseDocument validates CNPJ and returns 14 digits (RN-03.2, RN-03.9).
func ParseDocument(raw string) (string, error) {
	doc, err := tenantdomain.ParseCNPJDigits(raw)
	if err != nil {
		return "", mapTenantValidation(err)
	}
	return doc, nil
}

// NormalizePhone validates and normalizes a Brazil phone (RN-03.9).
func NormalizePhone(raw string) (string, error) {
	phone, err := tenantdomain.NormalizeBrazilPhone(raw)
	if err != nil {
		return "", &ValidationError{Field: "phone", Rule: "invalid_phone", Message: err.Error()}
	}
	if phone == "" {
		return "", &ValidationError{Field: "phone", Rule: "required", Message: "phone is required"}
	}
	return phone, nil
}

// NormalizeOptionalEmail trims email; empty becomes nil.
func NormalizeOptionalEmail(raw string) (*string, error) {
	email := strings.TrimSpace(raw)
	if email == "" {
		return nil, nil
	}
	if !emailPattern.MatchString(email) {
		return nil, &ValidationError{Field: "email", Rule: "invalid", Message: "invalid email format"}
	}
	return &email, nil
}

// NormalizeCurrency returns uppercase ISO currency, default BRL.
func NormalizeCurrency(raw string) string {
	c := strings.ToUpper(strings.TrimSpace(raw))
	if c == "" {
		return defaultCurrency
	}
	return c
}

// ValidateCurrency checks 3-letter currency code.
func ValidateCurrency(currency string) error {
	if len(currency) != 3 {
		return &ValidationError{Field: "currency", Rule: "invalid", Message: "currency must be 3 characters"}
	}
	return nil
}

// ValidateContractParams validates commercial contract fields (RN-03.3).
func ValidateContractParams(contractedVehicles, seatsPerVehicle, contractRoutesCount int, contractClosedValue string) error {
	if contractedVehicles < 1 {
		return &ValidationError{Field: "contracted_vehicles", Rule: "min", Message: "contracted_vehicles must be at least 1"}
	}
	if seatsPerVehicle < 1 {
		return &ValidationError{Field: "seats_per_vehicle", Rule: "min", Message: "seats_per_vehicle must be at least 1"}
	}
	if contractRoutesCount < 1 {
		return &ValidationError{Field: "contract_routes_count", Rule: "min", Message: "contract_routes_count must be at least 1"}
	}
	val, err := decimal.NewFromString(strings.TrimSpace(contractClosedValue))
	if err != nil {
		return &ValidationError{Field: "contract_closed_value", Rule: "invalid", Message: "contract_closed_value must be a valid decimal"}
	}
	if val.IsNegative() {
		return &ValidationError{Field: "contract_closed_value", Rule: "min", Message: "contract_closed_value must be >= 0"}
	}
	return nil
}

// FormatContractValue normalizes decimal to two fractional digits for storage.
func FormatContractValue(raw string) (string, error) {
	val, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil {
		return "", &ValidationError{Field: "contract_closed_value", Rule: "invalid", Message: "contract_closed_value must be a valid decimal"}
	}
	return val.StringFixed(2), nil
}

// ValidateCreateFields validates all mandatory carrier fields on create/update.
func ValidateCreateFields(
	name, legalName, document, contactName, phone, email string,
	contractedVehicles, seatsPerVehicle, contractRoutesCount int,
	contractClosedValue, currency string,
) (normalizedDoc, normalizedPhone, formattedValue, normalizedCurrency string, normalizedEmail *string, err error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", "", "", "", nil, &ValidationError{Field: "name", Rule: "required", Message: "name is required"}
	}
	if utf8.RuneCountInString(name) < 2 {
		return "", "", "", "", nil, &ValidationError{Field: "name", Rule: "min_length", Message: "name must have at least 2 characters"}
	}

	legalName = strings.TrimSpace(legalName)
	if utf8.RuneCountInString(legalName) < 2 {
		return "", "", "", "", nil, &ValidationError{Field: "legal_name", Rule: "required", Message: "legal_name is required"}
	}

	normalizedDoc, err = ParseDocument(document)
	if err != nil {
		return "", "", "", "", nil, err
	}

	contactName = strings.TrimSpace(contactName)
	if contactName == "" {
		return "", "", "", "", nil, &ValidationError{Field: "contact_name", Rule: "required", Message: "contact_name is required"}
	}

	normalizedPhone, err = NormalizePhone(phone)
	if err != nil {
		return "", "", "", "", nil, err
	}

	normalizedEmail, err = NormalizeOptionalEmail(email)
	if err != nil {
		return "", "", "", "", nil, err
	}

	if err := ValidateContractParams(contractedVehicles, seatsPerVehicle, contractRoutesCount, contractClosedValue); err != nil {
		return "", "", "", "", nil, err
	}
	formattedValue, err = FormatContractValue(contractClosedValue)
	if err != nil {
		return "", "", "", "", nil, err
	}

	normalizedCurrency = NormalizeCurrency(currency)
	if err := ValidateCurrency(normalizedCurrency); err != nil {
		return "", "", "", "", nil, err
	}

	return normalizedDoc, normalizedPhone, formattedValue, normalizedCurrency, normalizedEmail, nil
}

// ValidateBaseLocation enforces the operational origin required by the
// optimization engine. Coordinates are confirmed by the administrator, not
// inferred by the solver.
func ValidateBaseLocation(address string, lat, lng float64) (string, float64, float64, error) {
	address = strings.TrimSpace(address)
	if address == "" {
		return "", 0, 0, &ValidationError{Field: "base_address", Rule: "required", Message: "base_address is required"}
	}
	if lat < -90 || lat > 90 {
		return "", 0, 0, &ValidationError{Field: "base_lat", Rule: "range", Message: "base_lat must be between -90 and 90"}
	}
	if lng < -180 || lng > 180 {
		return "", 0, 0, &ValidationError{Field: "base_lng", Rule: "range", Message: "base_lng must be between -180 and 180"}
	}
	return address, lat, lng, nil
}

func mapTenantValidation(err error) error {
	var ve *tenantdomain.ValidationError
	if errors.As(err, &ve) {
		return &ValidationError{Field: ve.Field, Rule: ve.Rule, Message: ve.Message}
	}
	return &ValidationError{Field: "document", Rule: "invalid", Message: "invalid CNPJ"}
}
