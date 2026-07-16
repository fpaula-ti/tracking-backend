package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
)

type DismissInsightUseCase struct {
	repo domain.InsightRepository
}

func NewDismissInsightUseCase(repo domain.InsightRepository) *DismissInsightUseCase {
	return &DismissInsightUseCase{repo: repo}
}

type DismissInsightInput struct {
	TenantID  uuid.UUID
	InsightID uuid.UUID
	UserID    uuid.UUID
	Note      string
}

func (uc *DismissInsightUseCase) Execute(ctx context.Context, in DismissInsightInput) (domain.Insight, error) {
	if uc.repo == nil {
		return domain.Insight{}, domain.ErrInsightNotFound
	}
	return uc.repo.Dismiss(ctx, in.TenantID, in.InsightID, in.UserID, in.Note)
}
