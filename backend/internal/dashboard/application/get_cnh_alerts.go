package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/dashboard/domain"
)

// GetCnhAlertsUseCase returns CNH expiry alert counts and critical drivers for the dashboard.
type GetCnhAlertsUseCase struct {
	repo domain.DashboardRepository
}

func NewGetCnhAlertsUseCase(repo domain.DashboardRepository) *GetCnhAlertsUseCase {
	return &GetCnhAlertsUseCase{repo: repo}
}

func (uc *GetCnhAlertsUseCase) Execute(ctx context.Context, tenantID uuid.UUID, limit int) (domain.CnhAlertsSnapshot, error) {
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}
	return uc.repo.GetCnhAlerts(ctx, tenantID, limit)
}
