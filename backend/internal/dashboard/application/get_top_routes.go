package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	dashdomain "github.com/FlavioVilaca/tracking/internal/dashboard/domain"
)

// GetTopRoutesUseCase returns the costliest routes in a period.
type GetTopRoutesUseCase struct {
	repo dashdomain.DashboardRepository
}

func NewGetTopRoutesUseCase(repo dashdomain.DashboardRepository) *GetTopRoutesUseCase {
	return &GetTopRoutesUseCase{repo: repo}
}

type GetTopRoutesInput struct {
	TenantID              uuid.UUID
	PeriodStart           time.Time
	PeriodEnd             time.Time
	Limit                 int
	IncludeLowReliability bool
}

func (uc *GetTopRoutesUseCase) Execute(ctx context.Context, in GetTopRoutesInput) ([]dashdomain.RouteRanking, error) {
	if uc == nil || uc.repo == nil {
		return nil, ErrUseCaseMisconfigured
	}
	if err := dashdomain.ValidatePeriod(in.PeriodStart, in.PeriodEnd); err != nil {
		return nil, err
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 5
	}
	if limit > 20 {
		limit = 20
	}
	return uc.repo.GetTopRoutesByCost(ctx, in.TenantID, in.PeriodStart, in.PeriodEnd, limit, in.IncludeLowReliability)
}
