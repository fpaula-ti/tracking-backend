package application

import (
	"errors"
	"testing"

	dataimportdomain "github.com/FlavioVilaca/tracking/internal/dataimport/domain"
)

func TestVehiclePreview_MaxRowsValidation(t *testing.T) {
	capacity := 10
	rows := make([]VehicleImportRow, 0, dataimportdomain.MaxRowsPerRequest+1)
	for i := 0; i <= dataimportdomain.MaxRowsPerRequest; i++ {
		rows = append(rows, VehicleImportRow{LicensePlate: "ABC-1234", PassengerCapacity: &capacity})
	}
	uc := NewVehicleImportUseCase(nil, nil, nil)
	_, err := uc.Preview(t.Context(), VehicleImportInput{Rows: rows})
	if err == nil {
		t.Fatalf("expected max rows error")
	}
	var ve *dataimportdomain.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected ValidationError, got %T", err)
	}
}
