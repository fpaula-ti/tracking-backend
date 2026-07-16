package domain

// ValidationError describes invalid input for identity use cases.
type ValidationError struct {
	Field   string
	Rule    string
	Message string
}

func (e *ValidationError) Error() string { return e.Message }
