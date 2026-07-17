package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

type Status string

const (
	StatusOpen       Status = "open"
	StatusInProgress Status = "in_progress"
	StatusResolved   Status = "resolved"
	StatusClosed     Status = "closed"
)

type Severity string

const (
	SeverityLow      Severity = "low"
	SeverityMedium   Severity = "medium"
	SeverityHigh     Severity = "high"
	SeverityCritical Severity = "critical"
)

type Category string

const (
	CategoryCollision Category = "collision"
	CategoryDelay     Category = "delay"
	CategoryPolice    Category = "police"
)

func (c Category) Valid() bool {
	switch c {
	case CategoryCollision, CategoryDelay, CategoryPolice:
		return true
	default:
		return false
	}
}

func (s Status) Valid() bool {
	switch s {
	case StatusOpen, StatusInProgress, StatusResolved, StatusClosed:
		return true
	default:
		return false
	}
}

func (s Severity) Valid() bool {
	switch s {
	case SeverityLow, SeverityMedium, SeverityHigh, SeverityCritical:
		return true
	default:
		return false
	}
}

func CanTransition(from, to Status) bool {
	switch from {
	case StatusOpen:
		return to == StatusInProgress || to == StatusResolved || to == StatusClosed
	case StatusInProgress:
		return to == StatusResolved || to == StatusClosed
	case StatusResolved:
		return to == StatusClosed
	default:
		return false
	}
}

type Occurrence struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	Code        string
	Title       string
	Description string
	Severity    Severity
	Category    Category
	Status      Status
	VehicleID   *uuid.UUID
	DriverID    *uuid.UUID
	ReportedAt  time.Time
	FinalReport *string
	ClosedAt    *time.Time
	CreatedBy   uuid.UUID
	UpdatedBy   uuid.UUID
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type OccurrenceEvidence struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	OccurrenceID uuid.UUID
	Kind         string
	Title        string
	Description  *string
	S3Key        *string
	URL          *string
	UploadedBy   uuid.UUID
	CreatedAt    time.Time
}

type OccurrenceStatusChange struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	OccurrenceID uuid.UUID
	FromStatus   *Status
	ToStatus     Status
	Reason       *string
	ChangedBy    uuid.UUID
	ChangedAt    time.Time
}

func (o Occurrence) EnsureMutable() error {
	if o.Status == StatusClosed {
		return ErrOccurrenceClosed
	}
	return nil
}

func (o Occurrence) EnsureOpen() error {
	if o.Status != StatusOpen {
		return fmt.Errorf("%w: status=%s", ErrOccurrenceNotOpen, o.Status)
	}
	return nil
}
