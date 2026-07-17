package application

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/occurrence/domain"
)

type CreateOccurrenceInput struct {
	TenantID    uuid.UUID
	UserID      uuid.UUID
	Title       string
	Description string
	Severity    domain.Severity
	Category    string
	VehicleID   *uuid.UUID
	DriverID    *uuid.UUID
	ReportedAt  time.Time
}

type CreateOccurrenceUseCase struct {
	repo domain.Repository
	now  func() time.Time
}

func NewCreateOccurrenceUseCase(repo domain.Repository) *CreateOccurrenceUseCase {
	return &CreateOccurrenceUseCase{repo: repo, now: time.Now}
}

func (uc *CreateOccurrenceUseCase) Execute(ctx context.Context, in CreateOccurrenceInput) (*domain.Occurrence, error) {
	if !in.Severity.Valid() {
		return nil, domain.ErrInvalidOccurrenceLevel
	}
	category := domain.Category(in.Category)
	if !category.Valid() {
		return nil, domain.ErrInvalidOccurrenceCategory
	}
	year := in.ReportedAt.UTC().Year()
	count, err := uc.repo.CountByTenantYear(ctx, in.TenantID, year)
	if err != nil {
		return nil, err
	}
	code := fmt.Sprintf("OC-%d-%04d", year, count+1)
	now := uc.now().UTC()
	o := &domain.Occurrence{
		ID:          uuid.New(),
		TenantID:    in.TenantID,
		Code:        code,
		Title:       in.Title,
		Description: in.Description,
		Severity:    in.Severity,
		Category:    category,
		Status:      domain.StatusOpen,
		VehicleID:   in.VehicleID,
		DriverID:    in.DriverID,
		ReportedAt:  in.ReportedAt.UTC(),
		CreatedBy:   in.UserID,
		UpdatedBy:   in.UserID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := uc.repo.Create(ctx, o); err != nil {
		return nil, err
	}
	return o, nil
}
