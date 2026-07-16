package application

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	dashdomain "github.com/FlavioVilaca/tracking/internal/dashboard/domain"
)

var ErrUseCaseMisconfigured = errors.New("dashboard use case misconfigured")

// GetSummaryUseCase returns executive summary KPIs for a period.
type GetSummaryUseCase struct {
	repo dashdomain.DashboardRepository
}

func NewGetSummaryUseCase(repo dashdomain.DashboardRepository) *GetSummaryUseCase {
	return &GetSummaryUseCase{repo: repo}
}

type GetSummaryInput struct {
	TenantID              uuid.UUID
	PeriodStart           time.Time
	PeriodEnd             time.Time
	IncludeLowReliability bool
}

func (uc *GetSummaryUseCase) Execute(ctx context.Context, in GetSummaryInput) (dashdomain.ExecutiveSummary, error) {
	var zero dashdomain.ExecutiveSummary
	if uc == nil || uc.repo == nil {
		return zero, ErrUseCaseMisconfigured
	}
	if err := dashdomain.ValidatePeriod(in.PeriodStart, in.PeriodEnd); err != nil {
		return zero, err
	}
	return uc.repo.GetExecutiveSummary(ctx, in.TenantID, in.PeriodStart, in.PeriodEnd, in.IncludeLowReliability)
}
