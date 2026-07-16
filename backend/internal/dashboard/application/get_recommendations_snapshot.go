package application

import (
	"context"

	"github.com/google/uuid"

	dashdomain "github.com/FlavioVilaca/tracking/internal/dashboard/domain"
)

// GetRecommendationsSnapshotUseCase returns open insight counts by severity.
type GetRecommendationsSnapshotUseCase struct {
	repo dashdomain.DashboardRepository
}

func NewGetRecommendationsSnapshotUseCase(repo dashdomain.DashboardRepository) *GetRecommendationsSnapshotUseCase {
	return &GetRecommendationsSnapshotUseCase{repo: repo}
}

func (uc *GetRecommendationsSnapshotUseCase) Execute(ctx context.Context, tenantID uuid.UUID) (dashdomain.RecommendationCounts, error) {
	var zero dashdomain.RecommendationCounts
	if uc == nil || uc.repo == nil {
		return zero, ErrUseCaseMisconfigured
	}
	return uc.repo.GetRecommendationCounts(ctx, tenantID)
}
