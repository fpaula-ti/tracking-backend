package application

import (
	"context"
	"testing"

	"github.com/FlavioVilaca/tracking/internal/dataimport/domain"
	"github.com/google/uuid"
)

type vehicleLookupStub struct {
	carrier *domain.CarrierLookup
}

func (s *vehicleLookupStub) FindCarrierByDocumentDigits(context.Context, uuid.UUID, string) (*domain.CarrierLookup, error) {
	return s.carrier, nil
}
func (s *vehicleLookupStub) FindVehicleByPlateDigits(context.Context, uuid.UUID, string) (*domain.VehicleLookup, error) {
	return nil, nil
}
func (s *vehicleLookupStub) FindDriverByDocumentDigits(context.Context, uuid.UUID, string) (*domain.DriverLookup, error) {
	return nil, nil
}
func (s *vehicleLookupStub) FindPassengerByDocumentDigits(context.Context, uuid.UUID, string) (*domain.PassengerLookup, error) {
	return nil, nil
}
func (s *vehicleLookupStub) FindRouteByCode(context.Context, uuid.UUID, string) (*domain.RouteLookup, error) {
	return nil, nil
}

func TestVehiclePreview_DuplicatePlateBlocks(t *testing.T) {
	capacity := 20
	carrierDoc := "11.222.333/0001-81"
	uc := NewVehicleImportUseCase(&vehicleLookupStub{
		carrier: &domain.CarrierLookup{ID: uuid.New()},
	}, nil, nil)
	out, err := uc.Preview(t.Context(), VehicleImportInput{
		TenantID: uuid.New(),
		Rows: []VehicleImportRow{
			{CarrierDocument: &carrierDoc, LicensePlate: "ABC-1234", PassengerCapacity: &capacity},
			{CarrierDocument: &carrierDoc, LicensePlate: "ABC-1234", PassengerCapacity: &capacity},
		},
	})
	if err != nil {
		t.Fatalf("preview returned error: %v", err)
	}
	if out.CanCommit {
		t.Fatalf("expected can_commit false")
	}
	if !out.Rows[1].Blocking {
		t.Fatalf("expected duplicate row to block")
	}
	if out.Rows[1].DuplicateOfRowIndex == nil || *out.Rows[1].DuplicateOfRowIndex != 0 {
		t.Fatalf("expected duplicate_of_row_index=0")
	}
}

func TestVehiclePreview_MissingCarrierBlocks(t *testing.T) {
	capacity := 20
	uc := NewVehicleImportUseCase(&vehicleLookupStub{}, nil, nil)
	out, err := uc.Preview(t.Context(), VehicleImportInput{
		TenantID: uuid.New(),
		Rows: []VehicleImportRow{
			{LicensePlate: "ABC-1234", PassengerCapacity: &capacity},
		},
	})
	if err != nil {
		t.Fatalf("preview returned error: %v", err)
	}
	if out.CanCommit {
		t.Fatalf("expected can_commit false without carrier_document")
	}
}
