package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
)

type ListInsightsUseCase struct {
	repo domain.InsightRepository
}

func NewListInsightsUseCase(repo domain.InsightRepository) *ListInsightsUseCase {
	return &ListInsightsUseCase{repo: repo}
}

type ListInsightsInput struct {
	TenantID uuid.UUID
	Filter   domain.InsightFilter
}

type ListInsightsOutput struct {
	Items []domain.Insight
	Total int64
}

func (uc *ListInsightsUseCase) Execute(ctx context.Context, in ListInsightsInput) (*ListInsightsOutput, error) {
	if uc.repo == nil {
		return &ListInsightsOutput{}, nil
	}
	filter := in.Filter
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.PerPage <= 0 {
		filter.PerPage = 25
	}
	items, total, err := uc.repo.ListActive(ctx, in.TenantID, filter)
	if err != nil {
		return nil, err
	}
	return &ListInsightsOutput{Items: items, Total: total}, nil
}
