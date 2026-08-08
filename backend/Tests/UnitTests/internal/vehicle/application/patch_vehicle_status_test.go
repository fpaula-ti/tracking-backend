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

func TestPatchVehicleStatusUseCase_InvalidStatusValue(t *testing.T) {
	uc := application.NewPatchVehicleStatusUseCase(&stubRepo{})
	tid := uuid.New()
	vid := uuid.New()

	_, err := uc.Execute(context.Background(), application.PatchVehicleStatusInput{
		TenantID:  tid,
		VehicleID: vid,
		Status:    domain.VehicleStatus("unknown"),
	})
	require.Error(t, err)
}

func TestPatchVehicleStatusUseCase_VehicleNotFound(t *testing.T) {
	repo := &stubRepo{getErr: &domain.VehicleNotFoundError{}}
	uc := application.NewPatchVehicleStatusUseCase(repo)
	tid := uuid.New()
	vid := uuid.New()

	_, err := uc.Execute(context.Background(), application.PatchVehicleStatusInput{
		TenantID:  tid,
		VehicleID: vid,
		Status:    domain.VehicleStatusInactive,
	})
	require.Error(t, err)
	var nfe *domain.VehicleNotFoundError
	assert.ErrorAs(t, err, &nfe)
}

func TestPatchVehicleStatusUseCase_NoOpSameStatus(t *testing.T) {
	vid := uuid.New()
	tid := uuid.New()
	repo := &stubRepo{
		getVehicle: &domain.Vehicle{
			ID: vid, TenantID: tid, Status: domain.VehicleStatusActive,
			PassengerCapacity: 10, LicensePlate: "ABC1234",
		},
		countRoutes: 3,
	}
	uc := application.NewPatchVehicleStatusUseCase(repo)

	out, err := uc.Execute(context.Background(), application.PatchVehicleStatusInput{
		TenantID:  tid,
		VehicleID: vid,
		Status:    domain.VehicleStatusActive,
	})
	require.NoError(t, err)
	assert.Equal(t, domain.VehicleStatusActive, out.Vehicle.Status)
	assert.Equal(t, 3, out.ActivePlannedRouteCount)
	assert.Empty(t, out.Warnings)
}

func TestPatchVehicleStatusUseCase_SuccessWithInactiveWarning(t *testing.T) {
	vid := uuid.New()
	tid := uuid.New()
	repo := &stubRepo{
		getVehicle: &domain.Vehicle{
			ID: vid, TenantID: tid, Status: domain.VehicleStatusActive,
			PassengerCapacity: 10, LicensePlate: "ABC1234",
		},
		countRoutes: 2,
	}
	uc := application.NewPatchVehicleStatusUseCase(repo)

	out, err := uc.Execute(context.Background(), application.PatchVehicleStatusInput{
		TenantID:  tid,
		VehicleID: vid,
		Status:    domain.VehicleStatusInactive,
	})
	require.NoError(t, err)
	assert.Equal(t, domain.VehicleStatusInactive, out.Vehicle.Status)
	assert.Equal(t, 2, out.ActivePlannedRouteCount)
	assert.Contains(t, out.Warnings, "vehicle_has_planned_routes")
}

func TestPatchVehicleStatusUseCase_UpdateStatusError(t *testing.T) {
	vid := uuid.New()
	tid := uuid.New()
	repo := &stubRepo{
		getVehicle: &domain.Vehicle{
			ID: vid, TenantID: tid, Status: domain.VehicleStatusActive,
			PassengerCapacity: 10, LicensePlate: "ABC1234",
		},
		updateStatusErr: &domain.VehicleNotFoundError{},
	}
	uc := application.NewPatchVehicleStatusUseCase(repo)

	_, err := uc.Execute(context.Background(), application.PatchVehicleStatusInput{
		TenantID:  tid,
		VehicleID: vid,
		Status:    domain.VehicleStatusInactive,
	})
	require.Error(t, err)
}

func TestPatchVehicleStatusUseCase_ReactivateInactive(t *testing.T) {
	vid := uuid.New()
	tid := uuid.New()
	repo := &stubRepo{
		getVehicle: &domain.Vehicle{
			ID: vid, TenantID: tid, Status: domain.VehicleStatusInactive,
			PassengerCapacity: 10, LicensePlate: "ABC1234",
		},
	}
	uc := application.NewPatchVehicleStatusUseCase(repo)

	out, err := uc.Execute(context.Background(), application.PatchVehicleStatusInput{
		TenantID:  tid,
		VehicleID: vid,
		Status:    domain.VehicleStatusActive,
	})
	require.NoError(t, err)
	assert.Equal(t, domain.VehicleStatusActive, out.Vehicle.Status)
}
