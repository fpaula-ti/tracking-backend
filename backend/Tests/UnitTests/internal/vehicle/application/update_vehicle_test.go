package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/vehicle/application"
	"github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

func TestUpdateVehicleUseCase_InvalidPlate(t *testing.T) {
	tid, vid := uuid.New(), uuid.New()
	repo := &stubRepo{
		getVehicle: &domain.Vehicle{
			ID: vid, TenantID: tid, LicensePlate: "ABC1234", PassengerCapacity: 20,
			Status: domain.VehicleStatusActive,
		},
	}
	uc := application.NewUpdateVehicleUseCase(repo)

	_, err := uc.Execute(context.Background(), application.UpdateVehicleInput{
		TenantID: tid, ID: vid, CarrierID: uuid.New(), LicensePlate: "BAD", PassengerCapacity: 20,
	})
	require.Error(t, err)
}

func TestUpdateVehicleUseCase_CapacityWarningWhenPlannedRoutes(t *testing.T) {
	tid, vid := uuid.New(), uuid.New()
	repo := &stubRepo{
		getVehicle: &domain.Vehicle{
			ID: vid, TenantID: tid, LicensePlate: "ABC1234", PassengerCapacity: 20,
			Status: domain.VehicleStatusActive,
		},
		countRoutes: 1,
	}
	uc := application.NewUpdateVehicleUseCase(repo)

	out, err := uc.Execute(context.Background(), application.UpdateVehicleInput{
		TenantID: tid, ID: vid, CarrierID: uuid.New(), LicensePlate: "ABC1234", PassengerCapacity: 10,
	})
	require.NoError(t, err)
	assert.Contains(t, out.Warnings, "capacity_below_planned_routes")
	assert.Equal(t, 10, out.Vehicle.PassengerCapacity)
}

func TestUpdateVehicleUseCase_DuplicatePlateFromRepo(t *testing.T) {
	tid, vid := uuid.New(), uuid.New()
	repo := &stubRepo{
		getVehicle: &domain.Vehicle{
			ID: vid, TenantID: tid, LicensePlate: "ABC1234", PassengerCapacity: 20,
			Status: domain.VehicleStatusActive,
		},
		updateErr: &domain.DuplicateLicensePlateError{Plate: "XYZ9876"},
	}
	uc := application.NewUpdateVehicleUseCase(repo)

	_, err := uc.Execute(context.Background(), application.UpdateVehicleInput{
		TenantID: tid, ID: vid, CarrierID: uuid.New(), LicensePlate: "XYZ9876", PassengerCapacity: 20,
	})
	require.Error(t, err)
	var dup *domain.DuplicateLicensePlateError
	assert.ErrorAs(t, err, &dup)
}

func TestUpdateVehicleUseCase_VehicleNotFound(t *testing.T) {
	repo := &stubRepo{getErr: &domain.VehicleNotFoundError{}}
	uc := application.NewUpdateVehicleUseCase(repo)

	_, err := uc.Execute(context.Background(), application.UpdateVehicleInput{
		TenantID: uuid.New(), ID: uuid.New(), CarrierID: uuid.New(),
		LicensePlate: "ABC1234", PassengerCapacity: 10,
	})
	require.Error(t, err)
}

func TestUpdateVehicleUseCase_MissingCarrier(t *testing.T) {
	tid, vid := uuid.New(), uuid.New()
	repo := &stubRepo{getVehicle: &domain.Vehicle{ID: vid, TenantID: tid, LicensePlate: "ABC1234", PassengerCapacity: 20}}
	uc := application.NewUpdateVehicleUseCase(repo)

	_, err := uc.Execute(context.Background(), application.UpdateVehicleInput{
		TenantID: tid, ID: vid, LicensePlate: "ABC1234", PassengerCapacity: 20,
	})
	require.Error(t, err)
}

func TestUpdateVehicleUseCase_CarrierInactiveWarning(t *testing.T) {
	tid, vid := uuid.New(), uuid.New()
	repo := &stubRepo{
		getVehicle: &domain.Vehicle{ID: vid, TenantID: tid, LicensePlate: "ABC1234", PassengerCapacity: 20},
		carrierStatus: "inactive",
	}
	uc := application.NewUpdateVehicleUseCase(repo)

	out, err := uc.Execute(context.Background(), application.UpdateVehicleInput{
		TenantID: tid, ID: vid, CarrierID: uuid.New(), LicensePlate: "ABC1234", PassengerCapacity: 20,
	})
	require.NoError(t, err)
	assert.Contains(t, out.Warnings, "carrier_inactive")
}

func TestUpdateVehicleUseCase_InvalidCapacity(t *testing.T) {
	tid, vid := uuid.New(), uuid.New()
	repo := &stubRepo{getVehicle: &domain.Vehicle{ID: vid, TenantID: tid, LicensePlate: "ABC1234", PassengerCapacity: 20}}
	uc := application.NewUpdateVehicleUseCase(repo)

	_, err := uc.Execute(context.Background(), application.UpdateVehicleInput{
		TenantID: tid, ID: vid, CarrierID: uuid.New(), LicensePlate: "ABC1234", PassengerCapacity: 0,
	})
	require.Error(t, err)
}
