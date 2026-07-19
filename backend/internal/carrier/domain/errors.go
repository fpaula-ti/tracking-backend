package domain

import "fmt"

// ValidationError is returned for field-level input validation failures.
type ValidationError struct {
	Field   string
	Rule    string
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

// CarrierNotFoundError is returned when a carrier does not exist for the tenant.
type CarrierNotFoundError struct{}

func (e *CarrierNotFoundError) Error() string { return "carrier not found" }

// DuplicateCarrierDocumentError is returned when CNPJ already exists for the tenant (RN-03.2).
type DuplicateCarrierDocumentError struct {
	Document string
}

func (e *DuplicateCarrierDocumentError) Error() string {
	return fmt.Sprintf("duplicate carrier document: %s", e.Document)
}
