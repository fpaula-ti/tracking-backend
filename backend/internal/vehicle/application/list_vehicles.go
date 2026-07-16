package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

// ListVehiclesInput filters vehicles for a tenant.
type ListVehiclesInput struct {
	TenantID uuid.UUID
	Status   *domain.VehicleStatus
	Search   string
	Page     int
	Limit    int
}

// ListVehiclesOutput is a page of vehicles.
type ListVehiclesOutput struct {
	Vehicles []domain.Vehicle
	Total    int
}

// ListVehiclesUseCase lists vehicles with pagination.
type ListVehiclesUseCase struct {
	repo domain.Repository
}

// NewListVehiclesUseCase constructs the use case.
func NewListVehiclesUseCase(repo domain.Repository) *ListVehiclesUseCase {
	return &ListVehiclesUseCase{repo: repo}
}

// Execute returns vehicles matching the filter.
func (uc *ListVehiclesUseCase) Execute(ctx context.Context, in ListVehiclesInput) (ListVehiclesOutput, error) {
	if in.Status != nil && !in.Status.Valid() {
		return ListVehiclesOutput{}, &domain.ValidationError{Field: "status", Rule: "invalid", Message: "invalid status filter"}
	}
	rows, total, err := uc.repo.List(ctx, domain.VehicleFilter{
		TenantID: in.TenantID,
		Status:   in.Status,
		Search:   in.Search,
		Page:     in.Page,
		Limit:    in.Limit,
	})
	if err != nil {
		return ListVehiclesOutput{}, err
	}
	return ListVehiclesOutput{Vehicles: rows, Total: total}, nil
}
