package application

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// UpdatePassengerUseCase updates non-status fields (passenger.update).
type UpdatePassengerUseCase struct {
	repo domain.PassengerRepository
}

func NewUpdatePassengerUseCase(repo domain.PassengerRepository) *UpdatePassengerUseCase {
	return &UpdatePassengerUseCase{repo: repo}
}

type UpdatePassengerInput struct {
	TenantID                uuid.UUID
	ID                      uuid.UUID
	Name                    *string
	Document                *string
	ResidentialStreet       *string
	ResidentialNumber       *string
	ResidentialNeighborhood *string
	ResidentialCity         *string
	ResidentialState        *string
	ResidentialZip          *string
	ResidentialLat          *float64
	ResidentialLng          *float64
	GeocodeQuality          *domain.GeocodeQuality
	PhotoURL                *string
	Notes                   *string
}

func (uc *UpdatePassengerUseCase) Execute(ctx context.Context, in UpdatePassengerInput) (*domain.Passenger, error) {
	p, err := uc.repo.GetByID(ctx, in.TenantID, in.ID)
	if err != nil {
		return nil, err
	}
	if in.Name != nil {
		s := strings.TrimSpace(*in.Name)
		if s == "" {
			return nil, &domain.ValidationError{Field: "name", Rule: "required", Message: "name cannot be empty"}
		}
		p.Name = s
	}
	if in.Document != nil {
		doc := strings.TrimSpace(*in.Document)
		if doc == "" {
			p.Document = nil
		} else {
			p.Document = &doc
		}
	}
	if in.ResidentialStreet != nil {
		p.ResidentialStreet = strings.TrimSpace(*in.ResidentialStreet)
	}
	if in.ResidentialNumber != nil {
		p.ResidentialNumber = in.ResidentialNumber
	}
	if in.ResidentialNeighborhood != nil {
		p.ResidentialNeighborhood = in.ResidentialNeighborhood
	}
	if in.ResidentialCity != nil {
		p.ResidentialCity = strings.TrimSpace(*in.ResidentialCity)
	}
	if in.ResidentialState != nil {
		p.ResidentialState = strings.TrimSpace(*in.ResidentialState)
	}
	if in.ResidentialZip != nil {
		p.ResidentialZip = in.ResidentialZip
	}
	if in.ResidentialLat != nil || in.ResidentialLng != nil {
		p.ResidentialLat = in.ResidentialLat
		p.ResidentialLng = in.ResidentialLng
		if err := validateResidentialCoords(p.ResidentialLat, p.ResidentialLng); err != nil {
			return nil, err
		}
	}
	if in.GeocodeQuality != nil {
		if !in.GeocodeQuality.Valid() {
			return nil, &domain.ValidationError{Field: "geocode_quality", Rule: "enum", Message: "geocode_quality must be none, partial, or ok"}
		}
		p.GeocodeQuality = *in.GeocodeQuality
	}
	if in.PhotoURL != nil {
		p.PhotoURL = in.PhotoURL
	}
	if in.Notes != nil {
		p.Notes = in.Notes
	}
	if strings.TrimSpace(p.ResidentialStreet) == "" || strings.TrimSpace(p.ResidentialCity) == "" || strings.TrimSpace(p.ResidentialState) == "" {
		return nil, &domain.ValidationError{Field: "residential_street", Rule: "required", Message: "residential street, city and state are required"}
	}
	if err := uc.repo.Update(ctx, p); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, in.TenantID, in.ID)
}
