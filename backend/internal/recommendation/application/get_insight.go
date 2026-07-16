package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
)

type GetInsightUseCase struct {
	repo domain.InsightRepository
}

func NewGetInsightUseCase(repo domain.InsightRepository) *GetInsightUseCase {
	return &GetInsightUseCase{repo: repo}
}

func (uc *GetInsightUseCase) Execute(ctx context.Context, tenantID, id uuid.UUID) (domain.Insight, error) {
	if uc.repo == nil {
		return domain.Insight{}, domain.ErrInsightNotFound
	}
	return uc.repo.GetByID(ctx, tenantID, id)
}
