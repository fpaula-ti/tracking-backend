package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/driver/domain"
)

// ListDriversOutput is a paginated driver list.
type ListDriversOutput struct {
	Drivers []domain.Driver
	Total   int
}

// ListDriversUseCase lists drivers for a tenant.
type ListDriversUseCase struct {
	repo domain.DriverRepository
}

func NewListDriversUseCase(repo domain.DriverRepository) *ListDriversUseCase {
	return &ListDriversUseCase{repo: repo}
}

func (uc *ListDriversUseCase) Execute(ctx context.Context, tenantID uuid.UUID, status *domain.DriverStatus, cnhAlert *domain.CNHAlertFilter, search string, page, limit int) (*ListDriversOutput, error) {
	drivers, total, err := uc.repo.List(ctx, domain.DriverFilter{
		TenantID: tenantID,
		Status:   status,
		CNHAlert: cnhAlert,
		Search:   search,
		Page:     page,
		Limit:    limit,
	})
	if err != nil {
		return nil, err
	}
	return &ListDriversOutput{Drivers: drivers, Total: total}, nil
}
