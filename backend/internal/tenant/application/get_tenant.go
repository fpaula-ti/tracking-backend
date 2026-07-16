package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/tenant/domain"
)

// GetTenantUseCase retrieves a single tenant by ID.
type GetTenantUseCase struct {
	repo domain.TenantRepository
}

func NewGetTenantUseCase(repo domain.TenantRepository) *GetTenantUseCase {
	return &GetTenantUseCase{repo: repo}
}

func (uc *GetTenantUseCase) Execute(ctx context.Context, id uuid.UUID) (*domain.Tenant, error) {
	return uc.repo.GetByID(ctx, id)
}

// ListTenantsInput holds filters for listing tenants.
type ListTenantsInput struct {
	Status *domain.TenantStatus
	Page   int
	Limit  int
}

// ListTenantsOutput holds the result page.
type ListTenantsOutput struct {
	Tenants []domain.Tenant
	Total   int
}

// ListTenantsUseCase returns a filtered, paginated list of tenants.
type ListTenantsUseCase struct {
	repo domain.TenantRepository
}

func NewListTenantsUseCase(repo domain.TenantRepository) *ListTenantsUseCase {
	return &ListTenantsUseCase{repo: repo}
}

func (uc *ListTenantsUseCase) Execute(ctx context.Context, in ListTenantsInput) (ListTenantsOutput, error) {
	if in.Limit <= 0 {
		in.Limit = 25
	}
	if in.Limit > 200 {
		in.Limit = 200
	}
	if in.Page <= 0 {
		in.Page = 1
	}

	tenants, total, err := uc.repo.List(ctx, domain.TenantFilter{
		Status: in.Status,
		Page:   in.Page,
		Limit:  in.Limit,
	})
	if err != nil {
		return ListTenantsOutput{}, err
	}

	return ListTenantsOutput{Tenants: tenants, Total: total}, nil
}
