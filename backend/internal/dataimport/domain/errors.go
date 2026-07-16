package domain

import "errors"

var (
	// ErrCannotCommit is returned when preview still has blocking rows.
	ErrCannotCommit = errors.New("data import cannot be committed: fix preview errors and retry")
)

// ValidationError represents payload validation failures.
type ValidationError struct {
	Field   string
	Rule    string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}
