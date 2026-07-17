package domain

import "errors"

var (
	ErrOccurrenceNotFound      = errors.New("occurrence not found")
	ErrOccurrenceClosed        = errors.New("occurrence is closed")
	ErrOccurrenceNotOpen       = errors.New("occurrence must be open")
	ErrInvalidOccurrenceStatus = errors.New("invalid occurrence status")
	ErrInvalidOccurrenceLevel    = errors.New("invalid occurrence severity")
	ErrInvalidOccurrenceCategory = errors.New("invalid occurrence category")
	ErrInvalidTransition       = errors.New("invalid occurrence status transition")
	ErrFinalReportRequired     = errors.New("final report is required")
)
