package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/dataimport/application"
	dataimportdomain "github.com/FlavioVilaca/tracking/internal/dataimport/domain"
	vehicleapp "github.com/FlavioVilaca/tracking/internal/vehicle/application"
	vehicledomain "github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

func TestVehicleImportExecute_CreatesWhenMissing(t *testing.T) {
	tenantID := uuid.New()
	userID := uuid.New()
	capacity := 22
	carrierID := uuid.New()
	lookup := &fakeLookup{
		carrier: &dataimportdomain.CarrierLookup{ID: carrierID},
		vehicle: nil,
	}
	repo := &vehicleRepoStub{}
	createUC := vehicleapp.NewCreateVehicleUseCase(repo)
	updateUC := vehicleapp.NewUpdateVehicleUseCase(repo)
	uc := application.NewVehicleImportUseCase(lookup, createUC, updateUC)

	out, err := uc.Execute(context.Background(), application.VehicleImportInput{
		TenantID: tenantID,
		UserID:   userID,
		Rows: []application.VehicleImportRow{{
			CarrierDocument:   strPtr("11.222.333/0001-81"),
			LicensePlate:      "ABC1D23",
			PassengerCapacity: &capacity,
		}},
	})
	require.NoError(t, err)
	require.Len(t, out.CreatedVehicleIDs, 1)
	assert.Empty(t, out.UpdatedVehicleIDs)
}

func TestVehicleImportExecute_UpdatesWhenExists(t *testing.T) {
	tenantID := uuid.New()
	userID := uuid.New()
	existingID := uuid.New()
	capacity := 30
	lookup := &fakeLookup{
		carrier: &dataimportdomain.CarrierLookup{ID: uuid.New()},
		vehicle: &dataimportdomain.VehicleLookup{
		ID: existingID, CarrierID: uuid.New(), LicensePlate: "ABC1D23", PassengerCapacity: 18,
	}}
	repo := &vehicleRepoStub{getVehicle: &vehicledomain.Vehicle{
		ID: existingID, TenantID: tenantID, CarrierID: uuid.New(), LicensePlate: "ABC1D23", PassengerCapacity: 18, Status: vehicledomain.VehicleStatusActive,
	}}
	createUC := vehicleapp.NewCreateVehicleUseCase(repo)
	updateUC := vehicleapp.NewUpdateVehicleUseCase(repo)
	uc := application.NewVehicleImportUseCase(lookup, createUC, updateUC)

	out, err := uc.Execute(context.Background(), application.VehicleImportInput{
		TenantID: tenantID,
		UserID:   userID,
		Rows: []application.VehicleImportRow{{
			CarrierDocument:   strPtr("11.222.333/0001-81"),
			LicensePlate:      "ABC1D23",
			PassengerCapacity: &capacity,
		}},
	})
	require.NoError(t, err)
	require.Len(t, out.UpdatedVehicleIDs, 1)
	assert.Equal(t, existingID, out.UpdatedVehicleIDs[0])
}

func TestVehicleImportExecute_CannotCommit(t *testing.T) {
	uc := application.NewVehicleImportUseCase(&fakeLookup{}, vehicleapp.NewCreateVehicleUseCase(&vehicleRepoStub{}), vehicleapp.NewUpdateVehicleUseCase(&vehicleRepoStub{}))
	_, err := uc.Execute(context.Background(), application.VehicleImportInput{
		TenantID: uuid.New(),
		UserID:   uuid.New(),
		Rows:     []application.VehicleImportRow{{LicensePlate: ""}},
	})
	require.ErrorIs(t, err, dataimportdomain.ErrCannotCommit)
}
