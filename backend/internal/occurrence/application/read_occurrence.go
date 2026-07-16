package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/occurrence/domain"
)

type ReadOccurrenceUseCase struct {
	repo domain.Repository
}

func NewReadOccurrenceUseCase(repo domain.Repository) *ReadOccurrenceUseCase {
	return &ReadOccurrenceUseCase{repo: repo}
}

func (uc *ReadOccurrenceUseCase) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Occurrence, error) {
	return uc.repo.GetByID(ctx, tenantID, id)
}

func (uc *ReadOccurrenceUseCase) List(ctx context.Context, tenantID uuid.UUID, filter domain.ListFilter) ([]domain.Occurrence, int64, error) {
	return uc.repo.List(ctx, tenantID, filter)
}

func (uc *ReadOccurrenceUseCase) FinancialSummary(ctx context.Context, tenantID, occurrenceID uuid.UUID) (domain.FinancialSummary, error) {
	return uc.repo.GetFinancialSummary(ctx, tenantID, occurrenceID)
}
