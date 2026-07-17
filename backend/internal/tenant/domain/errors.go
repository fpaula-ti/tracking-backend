package domain

import (
	"fmt"
	"strings"
)

// ValidationError is returned for field-level input validation failures.
type ValidationError struct {
	Field   string
	Rule    string
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

// ErrTenantNotFound is returned when a tenant lookup finds no matching record.
var ErrTenantNotFound = &TenantNotFoundError{}

// TenantNotFoundError is the typed sentinel for missing tenants.
type TenantNotFoundError struct{}

func (e *TenantNotFoundError) Error() string { return "tenant not found" }

// ErrDuplicateDocument is returned when a CNPJ already exists in the platform.
type DuplicateDocumentError struct {
	Document string
}

func (e *DuplicateDocumentError) Error() string {
	return fmt.Sprintf("tenant with document %s already exists", e.Document)
}

// DuplicateSlugError is returned when a slug already exists globally.
type DuplicateSlugError struct {
	Slug string
}

func (e *DuplicateSlugError) Error() string {
	return fmt.Sprintf("tenant with slug %q already exists", e.Slug)
}

// DuplicateTenantNameError is returned when another tenant already uses the same
// nome fantasia (comparação case-insensitive após trim).
type DuplicateTenantNameError struct {
	Name string
}

func (e *DuplicateTenantNameError) Error() string {
	return fmt.Sprintf("tenant name already exists: %q", e.Name)
}

// DuplicateTenantLegalNameError is returned when another tenant already uses the same
// razão social (comparação case-insensitive após trim).
type DuplicateTenantLegalNameError struct {
	LegalName string
}

func (e *DuplicateTenantLegalNameError) Error() string {
	return fmt.Sprintf("tenant legal_name already exists: %q", e.LegalName)
}

// ErrInvalidCNPJ is returned when the CNPJ fails format or check-digit validation.
type InvalidCNPJError struct {
	Value string
}

func (e *InvalidCNPJError) Error() string {
	return fmt.Sprintf("invalid CNPJ: %q", e.Value)
}

// ErrInvalidTimezone is returned when the timezone string is not a valid IANA zone.
type InvalidTimezoneError struct {
	Value string
}

func (e *InvalidTimezoneError) Error() string {
	return fmt.Sprintf("invalid timezone: %q", e.Value)
}

// UnknownIbgeMunicipioError is returned when ibge_municipio_id does not exist in the reference table.
type UnknownIbgeMunicipioError struct {
	Codigo int
}

func (e *UnknownIbgeMunicipioError) Error() string {
	return fmt.Sprintf("unknown IBGE municipality code: %d", e.Codigo)
}

// ErrInvalidConfigRange is returned when a config value falls outside the allowed range.
type InvalidConfigRangeError struct {
	Field string
	Min   int
	Max   int
	Value int
}

func (e *InvalidConfigRangeError) Error() string {
	return fmt.Sprintf("config field %s value %d is out of allowed range [%d, %d]",
		e.Field, e.Value, e.Min, e.Max)
}

// InvalidTenantStatusError is returned when PATCH /tenants/{id}/status receives a non-enum status (B4 / RN-01.7).
type InvalidTenantStatusError struct {
	Received string
	Allowed  []string
}

func (e *InvalidTenantStatusError) Error() string {
	return fmt.Sprintf("invalid tenant status '%s', expected one of [%s]",
		e.Received, strings.Join(e.Allowed, " "))
}
