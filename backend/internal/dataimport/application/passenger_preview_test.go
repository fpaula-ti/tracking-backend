package application

import (
	"context"
	"testing"

	"github.com/FlavioVilaca/tracking/internal/dataimport/domain"
	"github.com/google/uuid"
)

type lookupStub struct {
	passenger *domain.PassengerLookup
}

func (s *lookupStub) FindVehicleByPlateDigits(context.Context, uuid.UUID, string) (*domain.VehicleLookup, error) {
	return nil, nil
}
func (s *lookupStub) FindDriverByDocumentDigits(context.Context, uuid.UUID, string) (*domain.DriverLookup, error) {
	return nil, nil
}
func (s *lookupStub) FindPassengerByDocumentDigits(context.Context, uuid.UUID, string) (*domain.PassengerLookup, error) {
	return s.passenger, nil
}
func (s *lookupStub) FindRouteByCode(context.Context, uuid.UUID, string) (*domain.RouteLookup, error) {
	return nil, nil
}
func (s *lookupStub) FindCarrierByDocumentDigits(context.Context, uuid.UUID, string) (*domain.CarrierLookup, error) {
	return nil, nil
}

func TestPassengerPreview_UpsertExistingPassengerAllowed(t *testing.T) {
	tenantID := uuid.New()
	uc := NewPassengerImportUseCase(
		&lookupStub{passenger: &domain.PassengerLookup{ID: uuid.New()}},
		nil,
		nil,
		nil,
	)
	doc := "111.222.333-44"
	street := "Rua A"
	city := "Manaus"
	state := "AM"
	out, err := uc.Preview(t.Context(), PassengerImportInput{
		TenantID: tenantID,
		Rows: []PassengerImportRow{
			{
				Name:              "Maria",
				Document:          &doc,
				ResidentialStreet: &street,
				ResidentialCity:   &city,
				ResidentialState:  &state,
			},
		},
	})
	if err != nil {
		t.Fatalf("preview error: %v", err)
	}
	if !out.CanCommit {
		t.Fatalf("expected upsert of existing passenger to be allowed")
	}
}

func TestPassengerPreview_MissingRequiredFieldsBlocks(t *testing.T) {
	tenantID := uuid.New()
	uc := NewPassengerImportUseCase(&lookupStub{}, nil, nil, nil)
	out, err := uc.Preview(t.Context(), PassengerImportInput{
		TenantID: tenantID,
		Rows:     []PassengerImportRow{{Name: ""}},
	})
	if err != nil {
		t.Fatalf("preview error: %v", err)
	}
	if out.CanCommit {
		t.Fatalf("expected validation errors to block commit")
	}
}
