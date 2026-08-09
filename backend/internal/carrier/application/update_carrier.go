package application

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/carrier/domain"
)

// UpdateCarrierInput holds mutable carrier fields (status excluded — use patch).
type UpdateCarrierInput struct {
	TenantID            uuid.UUID
	ID                  uuid.UUID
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

// UpdateCarrierOutput returns the updated carrier.
type UpdateCarrierOutput struct {
	Carrier *domain.Carrier
}

// UpdateCarrierUseCase updates carrier cadastral fields (RN-03.7).
type UpdateCarrierUseCase struct {
	repo domain.Repository
}

// NewUpdateCarrierUseCase constructs the use case.
func NewUpdateCarrierUseCase(repo domain.Repository) *UpdateCarrierUseCase {
	return &UpdateCarrierUseCase{repo: repo}
}

// Execute validates and persists carrier updates.
func (uc *UpdateCarrierUseCase) Execute(ctx context.Context, in UpdateCarrierInput) (UpdateCarrierOutput, error) {
	cur, err := uc.repo.GetByID(ctx, in.TenantID, in.ID)
	if err != nil {
		return UpdateCarrierOutput{}, err
	}
	baseAddress, baseLat, baseLng, err := domain.ValidateBaseLocation(in.BaseAddress, in.BaseLat, in.BaseLng)
	if err != nil {
		return UpdateCarrierOutput{}, err
	}

	doc, phone, value, currency, email, err := domain.ValidateCreateFields(
		in.Name, in.LegalName, in.Document, in.ContactName, in.Phone, in.Email,
		in.ContractedVehicles, in.SeatsPerVehicle, in.ContractRoutesCount,
		in.ContractClosedValue, in.Currency,
	)
	if err != nil {
		return UpdateCarrierOutput{}, err
	}

	cur.Name = strings.TrimSpace(in.Name)
	cur.LegalName = strings.TrimSpace(in.LegalName)
	cur.Document = doc
	cur.ContactName = strings.TrimSpace(in.ContactName)
	cur.Phone = phone
	cur.Email = email
	cur.ContractedVehicles = in.ContractedVehicles
	cur.SeatsPerVehicle = in.SeatsPerVehicle
	cur.ContractRoutesCount = in.ContractRoutesCount
	cur.ContractClosedValue = value
	cur.Currency = currency
	cur.Notes = trimPtr(in.Notes)
	cur.BaseAddress = baseAddress
	cur.BaseLat = baseLat
	cur.BaseLng = baseLng

	if err := uc.repo.Update(ctx, cur); err != nil {
		return UpdateCarrierOutput{}, err
	}
	return UpdateCarrierOutput{Carrier: cur}, nil
}
