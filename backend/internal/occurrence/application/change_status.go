package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/occurrence/domain"
)

type ChangeStatusInput struct {
	TenantID uuid.UUID
	UserID   uuid.UUID
	ID       uuid.UUID
	Status   domain.Status
	Reason   *string
}

type ChangeStatusUseCase struct {
	repo domain.Repository
}

func NewChangeStatusUseCase(repo domain.Repository) *ChangeStatusUseCase {
	return &ChangeStatusUseCase{repo: repo}
}

func (uc *ChangeStatusUseCase) Execute(ctx context.Context, in ChangeStatusInput) (*domain.Occurrence, error) {
	if !in.Status.Valid() {
		return nil, domain.ErrInvalidOccurrenceStatus
	}
	return uc.repo.ChangeStatus(ctx, in.TenantID, in.ID, in.Status, in.Reason, in.UserID, time.Now().UTC())
}
