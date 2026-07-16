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
		TenantID: tid, ID: vid, LicensePlate: "BAD", PassengerCapacity: 20,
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
		TenantID: tid, ID: vid, LicensePlate: "ABC1234", PassengerCapacity: 10,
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
		TenantID: tid, ID: vid, LicensePlate: "XYZ9876", PassengerCapacity: 20,
	})
	require.Error(t, err)
	var dup *domain.DuplicateLicensePlateError
	assert.ErrorAs(t, err, &dup)
}
