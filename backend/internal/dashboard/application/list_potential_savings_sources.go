package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	dashdomain "github.com/FlavioVilaca/tracking/internal/dashboard/domain"
)

// ListPotentialSavingsSourcesUseCase returns paginated optimization-study savings sources.
type ListPotentialSavingsSourcesUseCase struct {
	repo dashdomain.DashboardRepository
}

func NewListPotentialSavingsSourcesUseCase(repo dashdomain.DashboardRepository) *ListPotentialSavingsSourcesUseCase {
	return &ListPotentialSavingsSourcesUseCase{repo: repo}
}

type ListPotentialSavingsSourcesInput struct {
	TenantID    uuid.UUID
	PeriodStart time.Time
	PeriodEnd   time.Time
	Page        int
	PerPage     int
}

func (uc *ListPotentialSavingsSourcesUseCase) Execute(ctx context.Context, in ListPotentialSavingsSourcesInput) (dashdomain.SavingsSourcesPage, error) {
	var zero dashdomain.SavingsSourcesPage
	if uc == nil || uc.repo == nil {
		return zero, ErrUseCaseMisconfigured
	}
	if err := dashdomain.ValidatePeriod(in.PeriodStart, in.PeriodEnd); err != nil {
		return zero, err
	}
	page := in.Page
	if page < 1 {
		page = 1
	}
	perPage := in.PerPage
	if perPage < 1 {
		perPage = 25
	}
	if perPage > 100 {
		perPage = 100
	}
	offset := (page - 1) * perPage
	return uc.repo.GetPotentialSavingsSources(ctx, in.TenantID, in.PeriodStart, in.PeriodEnd, perPage, offset)
}
