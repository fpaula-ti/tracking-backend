package application

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/carrier/domain"
)

// CreateCarrierInput holds fields to create a carrier.
type CreateCarrierInput struct {
	TenantID            uuid.UUID
	Name                string
	LegalName           string
	Document            string
	ContactName         string
	Phone               string
	Email               string
	ContractedVehicles  int
	SeatsPerVehicle     int
	ContractRoutesCount int
	ContractClosedValue string
	Currency            string
	Notes               *string
	BaseAddress         string
	BaseLat             float64
	BaseLng             float64
}

// CreateCarrierOutput is returned after successful creation.
type CreateCarrierOutput struct {
	Carrier *domain.Carrier
}

// CreateCarrierUseCase creates a carrier as active (RN-03.1).
type CreateCarrierUseCase struct {
	repo domain.Repository
}

// NewCreateCarrierUseCase constructs the use case.
func NewCreateCarrierUseCase(repo domain.Repository) *CreateCarrierUseCase {
	return &CreateCarrierUseCase{repo: repo}
}

// Execute validates and persists a new carrier.
func (uc *CreateCarrierUseCase) Execute(ctx context.Context, in CreateCarrierInput) (CreateCarrierOutput, error) {
	doc, phone, value, currency, email, err := domain.ValidateCreateFields(
		in.Name, in.LegalName, in.Document, in.ContactName, in.Phone, in.Email,
		in.ContractedVehicles, in.SeatsPerVehicle, in.ContractRoutesCount,
		in.ContractClosedValue, in.Currency,
	)
	if err != nil {
		return CreateCarrierOutput{}, err
	}
	baseAddress, baseLat, baseLng, err := domain.ValidateBaseLocation(in.BaseAddress, in.BaseLat, in.BaseLng)
	if err != nil {
		return CreateCarrierOutput{}, err
	}

	c := &domain.Carrier{
		ID:                  uuid.New(),
		TenantID:            in.TenantID,
		Name:                strings.TrimSpace(in.Name),
		LegalName:           strings.TrimSpace(in.LegalName),
		Document:            doc,
		ContactName:         strings.TrimSpace(in.ContactName),
		Phone:               phone,
		Email:               email,
		ContractedVehicles:  in.ContractedVehicles,
		SeatsPerVehicle:     in.SeatsPerVehicle,
		ContractRoutesCount: in.ContractRoutesCount,
		ContractClosedValue: value,
		Currency:            currency,
		Notes:               trimPtr(in.Notes),
		BaseAddress:         baseAddress,
		BaseLat:             baseLat,
		BaseLng:             baseLng,
		Status:              domain.CarrierStatusActive,
	}

	if err := uc.repo.Create(ctx, c); err != nil {
		return CreateCarrierOutput{}, err
	}
	return CreateCarrierOutput{Carrier: c}, nil
}

func trimPtr(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	return &t
}
