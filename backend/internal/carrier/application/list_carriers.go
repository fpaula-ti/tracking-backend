package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/carrier/domain"
)

// ListCarriersInput filters carriers for a tenant.
type ListCarriersInput struct {
	TenantID uuid.UUID
	Status   *domain.CarrierStatus
	Search   string
	Page     int
	Limit    int
}

// ListCarriersOutput is a page of carriers.
type ListCarriersOutput struct {
	Carriers []domain.Carrier
	Total    int
}

// ListCarriersUseCase lists carriers with pagination.
type ListCarriersUseCase struct {
	repo domain.Repository
}

// NewListCarriersUseCase constructs the use case.
func NewListCarriersUseCase(repo domain.Repository) *ListCarriersUseCase {
	return &ListCarriersUseCase{repo: repo}
}

// Execute returns carriers matching the filter.
func (uc *ListCarriersUseCase) Execute(ctx context.Context, in ListCarriersInput) (ListCarriersOutput, error) {
	if in.Status != nil && !in.Status.Valid() {
		return ListCarriersOutput{}, &domain.ValidationError{Field: "status", Rule: "invalid", Message: "invalid status filter"}
	}
	rows, total, err := uc.repo.List(ctx, domain.CarrierFilter{
		TenantID: in.TenantID,
		Status:   in.Status,
		Search:   in.Search,
		Page:     in.Page,
		Limit:    in.Limit,
	})
	if err != nil {
		return ListCarriersOutput{}, err
	}
	return ListCarriersOutput{Carriers: rows, Total: total}, nil
}
