package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type ListFilter struct {
	Status  *Status
	Severity *Severity
	Query   string
	Page    int
	PerPage int
}

type Repository interface {
	Create(ctx context.Context, o *Occurrence) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Occurrence, error)
	List(ctx context.Context, tenantID uuid.UUID, filter ListFilter) ([]Occurrence, int64, error)
	UpdateOpen(ctx context.Context, o *Occurrence) error
	ChangeStatus(ctx context.Context, tenantID, id uuid.UUID, to Status, reason *string, changedBy uuid.UUID, changedAt time.Time) (*Occurrence, error)
	Close(ctx context.Context, tenantID, id uuid.UUID, finalReport string, changedBy uuid.UUID, closedAt time.Time) (*Occurrence, error)
	AddEvidence(ctx context.Context, e *OccurrenceEvidence) error
	ListEvidences(ctx context.Context, tenantID, occurrenceID uuid.UUID) ([]OccurrenceEvidence, error)
	GetFinancialSummary(ctx context.Context, tenantID, occurrenceID uuid.UUID) (FinancialSummary, error)
	CountByTenantYear(ctx context.Context, tenantID uuid.UUID, year int) (int64, error)
}
