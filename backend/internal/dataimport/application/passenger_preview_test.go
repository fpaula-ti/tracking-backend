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
func (s *lookupStub) FindRouteByCodeAndClient(context.Context, uuid.UUID, uuid.UUID, string) (*domain.RouteLookup, error) {
	return nil, nil
}

func TestPassengerPreview_UpsertSameClientDoesNotBlock(t *testing.T) {
	tenantID := uuid.New()
	clientID := uuid.New()
	uc := NewPassengerImportUseCase(
		&lookupStub{passenger: &domain.PassengerLookup{ID: uuid.New(), ClientID: clientID}},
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
		ClientID: clientID,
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
		t.Fatalf("expected upsert same client to be allowed")
	}
}

func TestPassengerPreview_ExistingAnotherClientBlocks(t *testing.T) {
	tenantID := uuid.New()
	clientID := uuid.New()
	otherClientID := uuid.New()
	uc := NewPassengerImportUseCase(
		&lookupStub{passenger: &domain.PassengerLookup{ID: uuid.New(), ClientID: otherClientID}},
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
		ClientID: clientID,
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
	if out.CanCommit {
		t.Fatalf("expected client mismatch to block")
	}
}
