package application

import "testing"

func TestVehiclePreview_DuplicatePlateBlocks(t *testing.T) {
	capacity := 20
	uc := NewVehicleImportUseCase(nil, nil, nil)
	out, err := uc.Preview(t.Context(), VehicleImportInput{
		Rows: []VehicleImportRow{
			{LicensePlate: "ABC-1234", PassengerCapacity: &capacity},
			{LicensePlate: "ZZZ-1234", PassengerCapacity: &capacity},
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
