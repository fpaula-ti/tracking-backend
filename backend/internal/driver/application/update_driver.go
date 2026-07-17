package application

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/driver/domain"
)

// UpdateDriverInput holds all mutable driver profile fields (all required on update).
type UpdateDriverInput struct {
	TenantID uuid.UUID
	ID       uuid.UUID
	Name     string
	Document string
	Phone    string
	Email    string
}

// UpdateDriverOutput returns the updated driver.
type UpdateDriverOutput struct {
	Driver *domain.Driver
}

// UpdateDriverUseCase updates driver profile fields (RN-06.10 — no delete).
type UpdateDriverUseCase struct {
	repo domain.DriverRepository
}

func NewUpdateDriverUseCase(repo domain.DriverRepository) *UpdateDriverUseCase {
	return &UpdateDriverUseCase{repo: repo}
}

func (uc *UpdateDriverUseCase) Execute(ctx context.Context, in UpdateDriverInput) (*UpdateDriverOutput, error) {
	cur, err := uc.repo.GetByID(ctx, in.TenantID, in.ID)
	if err != nil {
		return nil, err
	}

	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, &domain.ValidationError{Field: "name", Rule: "required", Message: "name is required"}
	}
	doc := digitsOnly(strings.TrimSpace(in.Document))
	if err := ValidateCPF(doc); err != nil {
		return nil, err
	}
	email := strings.TrimSpace(in.Email)
	if err := ValidateEmail(email); err != nil {
		return nil, err
	}
	phone, err := ValidateDriverPhone(in.Phone)
	if err != nil {
		return nil, err
	}

	cur.Name = name
	cur.Document = doc
	cur.Email = email
	cur.Phone = phone

	if err := uc.repo.Update(ctx, cur); err != nil {
		return nil, err
	}
	return &UpdateDriverOutput{Driver: cur}, nil
}
