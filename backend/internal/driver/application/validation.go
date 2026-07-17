package application

import (
	"net/mail"
	"strings"
	"unicode"

	"github.com/FlavioVilaca/tracking/internal/driver/domain"
	tenantdomain "github.com/FlavioVilaca/tracking/internal/tenant/domain"
)

// ValidateCPF checks that document is exactly 11 digits (CPF storage format).
func ValidateCPF(document string) error {
	d := digitsOnly(document)
	if len(d) != 11 {
		return &domain.ValidationError{Field: "document", Rule: "cpf", Message: "document must be 11 digits (CPF)"}
	}
	return nil
}

// ValidateEmail checks a non-empty RFC5322-ish email address.
func ValidateEmail(email string) error {
	email = strings.TrimSpace(email)
	if email == "" {
		return &domain.ValidationError{Field: "email", Rule: "required", Message: "email is required"}
	}
	if _, err := mail.ParseAddress(email); err != nil {
		return &domain.ValidationError{Field: "email", Rule: "format", Message: "email is invalid"}
	}
	return nil
}

// ValidateDriverPhone normalizes and validates a Brazil phone with country code 55.
func ValidateDriverPhone(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", &domain.ValidationError{Field: "phone", Rule: "required", Message: "phone is required"}
	}
	phone, err := tenantdomain.NormalizeBrazilPhone(raw)
	if err != nil {
		return "", &domain.ValidationError{Field: "phone", Rule: "invalid_phone", Message: err.Error()}
	}
	return phone, nil
}

func digitsOnly(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
