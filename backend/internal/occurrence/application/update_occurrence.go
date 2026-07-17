package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/occurrence/domain"
)

type UpdateOccurrenceInput struct {
	TenantID    uuid.UUID
	UserID      uuid.UUID
	ID          uuid.UUID
	Title       string
	Description string
	Severity    domain.Severity
	Category    string
	VehicleID   *uuid.UUID
	DriverID    *uuid.UUID
}

type UpdateOccurrenceUseCase struct {
	repo domain.Repository
}

func NewUpdateOccurrenceUseCase(repo domain.Repository) *UpdateOccurrenceUseCase {
	return &UpdateOccurrenceUseCase{repo: repo}
}

func (uc *UpdateOccurrenceUseCase) Execute(ctx context.Context, in UpdateOccurrenceInput) (*domain.Occurrence, error) {
	o, err := uc.repo.GetByID(ctx, in.TenantID, in.ID)
	if err != nil {
		return nil, err
	}
	if err := o.EnsureOpen(); err != nil {
		return nil, err
	}
	if in.Severity.Valid() {
		o.Severity = in.Severity
	}
	if in.Title != "" {
		o.Title = in.Title
	}
	if in.Description != "" {
		o.Description = in.Description
	}
	if in.Category != "" {
		category := domain.Category(in.Category)
		if !category.Valid() {
			return nil, domain.ErrInvalidOccurrenceCategory
		}
		o.Category = category
	}
	o.VehicleID = in.VehicleID
	o.DriverID = in.DriverID
	o.UpdatedBy = in.UserID
	o.UpdatedAt = time.Now().UTC()
	if err := uc.repo.UpdateOpen(ctx, o); err != nil {
		return nil, err
	}
	return o, nil
}
