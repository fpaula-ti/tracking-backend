package domain

import "errors"

var (
	ErrInsightNotFound     = errors.New("insight not found")
	ErrInvalidInsightType  = errors.New("invalid insight type")
	ErrInvalidSeverity     = errors.New("invalid severity")
	ErrSnoozeInPast        = errors.New("snooze_until must be in the future")
	ErrInvalidValidWindow  = errors.New("valid_until must be on or after valid_from")
	ErrRouteIDRequired     = errors.New("route_id is required")
	ErrEmptyTitleOrSummary = errors.New("title and summary are required")
	ErrPIIInInsightText    = errors.New("insight text must not contain personal data")
)
