package domain

import "fmt"

// ValidationError is returned for field-level input validation failures.
type ValidationError struct {
	Field   string
	Rule    string
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

// DriverNotFoundError is returned when a driver does not exist for the tenant.
type DriverNotFoundError struct{}

func (e *DriverNotFoundError) Error() string { return "driver not found" }

// DuplicateDriverDocumentError is returned when document already exists for the tenant.
type DuplicateDriverDocumentError struct{}

func (e *DuplicateDriverDocumentError) Error() string {
	return "duplicate driver document for tenant"
}

// InvalidDriverStatusTransitionError is returned for forbidden status changes.
type InvalidDriverStatusTransitionError struct {
	From DriverStatus
	To   DriverStatus
}

func (e *InvalidDriverStatusTransitionError) Error() string {
	return fmt.Sprintf("invalid driver status transition from %s to %s", e.From, e.To)
}
