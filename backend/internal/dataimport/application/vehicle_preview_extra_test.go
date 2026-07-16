package application

import "testing"

func TestVehiclePreview_MissingCapacityBlocks(t *testing.T) {
	uc := NewVehicleImportUseCase(nil, nil, nil)
	out, err := uc.Preview(t.Context(), VehicleImportInput{
		Rows: []VehicleImportRow{{LicensePlate: "ABC-1234"}},
	})
	if err != nil {
		t.Fatalf("preview returned error: %v", err)
	}
	if out.CanCommit {
		t.Fatalf("expected can_commit false")
	}
}

func TestVehiclePreview_CapacityOutOfRangeBlocks(t *testing.T) {
	capacity := 999
	uc := NewVehicleImportUseCase(nil, nil, nil)
	out, err := uc.Preview(t.Context(), VehicleImportInput{
		Rows: []VehicleImportRow{{LicensePlate: "ABC-1234", PassengerCapacity: &capacity}},
	})
	if err != nil {
		t.Fatalf("preview returned error: %v", err)
	}
	if out.CanCommit {
		t.Fatalf("expected can_commit false")
	}
}
