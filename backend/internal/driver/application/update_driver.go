package application

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/driver/domain"
)

// UpdateDriverInput holds mutable driver fields; nil pointer means "leave unchanged".
type UpdateDriverInput struct {
	TenantID            uuid.UUID
	ID                  uuid.UUID
	Name                *string
	Document            *string
	CNHNumber           *string
	CNHExpiry           *time.Time
	Email               *string
	Phone               *string
	AddressStreet       *string
	AddressNumber       *string
	AddressNeighborhood *string
	AddressCity         *string
	AddressState        *string
	BaseLat             *float64
	BaseLng             *float64
	Notes               *string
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

	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" {
			return nil, &domain.ValidationError{Field: "name", Rule: "required", Message: "name cannot be empty"}
		}
		cur.Name = n
	}
	if in.Document != nil {
		cur.Document = normalizeOptionalString(in.Document)
	}
	if in.CNHNumber != nil {
		cur.CNHNumber = normalizeOptionalString(in.CNHNumber)
	}
	if in.CNHExpiry != nil {
		cur.CNHExpiry = in.CNHExpiry
	}
	if in.Email != nil {
		cur.Email = normalizeOptionalString(in.Email)
	}
	if in.Phone != nil {
		cur.Phone = normalizeOptionalString(in.Phone)
	}
	if in.AddressStreet != nil {
		cur.AddressStreet = normalizeOptionalString(in.AddressStreet)
	}
	if in.AddressNumber != nil {
		cur.AddressNumber = normalizeOptionalString(in.AddressNumber)
	}
	if in.AddressNeighborhood != nil {
		cur.AddressNeighborhood = normalizeOptionalString(in.AddressNeighborhood)
	}
	if in.AddressCity != nil {
		cur.AddressCity = normalizeOptionalString(in.AddressCity)
	}
	if in.AddressState != nil {
		cur.AddressState = normalizeOptionalString(in.AddressState)
	}
	if in.BaseLat != nil || in.BaseLng != nil {
		blat, blng := cur.BaseLat, cur.BaseLng
		if in.BaseLat != nil {
			blat = in.BaseLat
		}
		if in.BaseLng != nil {
			blng = in.BaseLng
		}
		if err := ValidateBaseCoordinates(blat, blng); err != nil {
			return nil, err
		}
		cur.BaseLat, cur.BaseLng = blat, blng
	}
	if in.Notes != nil {
		cur.Notes = normalizeOptionalString(in.Notes)
	}

	if err := uc.repo.Update(ctx, cur); err != nil {
		return nil, err
	}
	return &UpdateDriverOutput{Driver: cur}, nil
}
