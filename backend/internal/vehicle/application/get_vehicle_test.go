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

func TestGetVehicleUseCase_NotFound(t *testing.T) {
	repo := &stubRepo{getErr: &domain.VehicleNotFoundError{}}
	uc := application.NewGetVehicleUseCase(repo)
	tid, vid := uuid.New(), uuid.New()

	_, err := uc.Execute(context.Background(), tid, vid)
	require.Error(t, err)
	var nfe *domain.VehicleNotFoundError
	assert.ErrorAs(t, err, &nfe)
}

func TestGetVehicleUseCase_Success(t *testing.T) {
	tid, vid := uuid.New(), uuid.New()
	repo := &stubRepo{
		getVehicle: &domain.Vehicle{
			ID: vid, TenantID: tid, Status: domain.VehicleStatusActive,
			LicensePlate: "ABC1234", PassengerCapacity: 12,
		},
		countRoutes: 2,
		hasActiveFC: true,
	}
	uc := application.NewGetVehicleUseCase(repo)

	out, err := uc.Execute(context.Background(), tid, vid)
	require.NoError(t, err)
	assert.Equal(t, vid, out.Vehicle.ID)
	assert.Equal(t, 2, out.ActivePlannedRouteCount)
	assert.True(t, out.HasActiveFixedCosts)
}

func TestGetVehicleUseCase_CountRoutesError(t *testing.T) {
	tid, vid := uuid.New(), uuid.New()
	repo := &stubRepo{
		getVehicle: &domain.Vehicle{ID: vid, TenantID: tid, LicensePlate: "ABC1234", PassengerCapacity: 10},
		countErr:   assert.AnError,
	}
	uc := application.NewGetVehicleUseCase(repo)

	_, err := uc.Execute(context.Background(), tid, vid)
	require.Error(t, err)
}
