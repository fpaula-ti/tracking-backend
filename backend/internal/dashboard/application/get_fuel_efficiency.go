package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	dashdomain "github.com/FlavioVilaca/tracking/internal/dashboard/domain"
)

// GetFuelEfficiencyUseCase returns fuel balance KPIs from the latest consolidation snapshot in period.
type GetFuelEfficiencyUseCase struct {
	repo dashdomain.DashboardRepository
}

func NewGetFuelEfficiencyUseCase(repo dashdomain.DashboardRepository) *GetFuelEfficiencyUseCase {
	return &GetFuelEfficiencyUseCase{repo: repo}
}

type GetFuelEfficiencyInput struct {
	TenantID              uuid.UUID
	PeriodStart           time.Time
	PeriodEnd             time.Time
	Limit                 int
	IncludeLowReliability bool
}

func (uc *GetFuelEfficiencyUseCase) Execute(ctx context.Context, in GetFuelEfficiencyInput) (dashdomain.FuelEfficiencySnapshot, error) {
	var zero dashdomain.FuelEfficiencySnapshot
	if uc == nil || uc.repo == nil {
		return zero, ErrUseCaseMisconfigured
	}
	if err := dashdomain.ValidatePeriod(in.PeriodStart, in.PeriodEnd); err != nil {
		return zero, err
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 5
	}
	if limit > 20 {
		limit = 20
	}
	return uc.repo.GetFuelEfficiency(ctx, in.TenantID, in.PeriodStart, in.PeriodEnd, limit, in.IncludeLowReliability)
}
