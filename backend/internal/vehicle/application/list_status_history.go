package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

// ListVehicleStatusHistoryInput filters history rows.
type ListVehicleStatusHistoryInput struct {
	TenantID  uuid.UUID
	VehicleID uuid.UUID
	From      *time.Time
	To        *time.Time
	Page      int
	Limit     int
}

// ListVehicleStatusHistoryOutput is a page of history entries.
type ListVehicleStatusHistoryOutput struct {
	Entries []domain.VehicleStatusChange
	Total   int
}

// ListVehicleStatusHistoryUseCase lists append-only status changes.
type ListVehicleStatusHistoryUseCase struct {
	repo domain.Repository
}

// NewListVehicleStatusHistoryUseCase constructs the use case.
func NewListVehicleStatusHistoryUseCase(repo domain.Repository) *ListVehicleStatusHistoryUseCase {
	return &ListVehicleStatusHistoryUseCase{repo: repo}
}

// Execute returns paginated history or VehicleNotFoundError.
func (uc *ListVehicleStatusHistoryUseCase) Execute(ctx context.Context, in ListVehicleStatusHistoryInput) (ListVehicleStatusHistoryOutput, error) {
	rows, total, err := uc.repo.ListStatusHistory(ctx, domain.HistoryFilter{
		TenantID:  in.TenantID,
		VehicleID: in.VehicleID,
		From:      in.From,
		To:        in.To,
		Page:      in.Page,
		Limit:     in.Limit,
	})
	if err != nil {
		return ListVehicleStatusHistoryOutput{}, err
	}
	return ListVehicleStatusHistoryOutput{Entries: rows, Total: total}, nil
}
