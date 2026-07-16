package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/vehicle/application"
)

func TestCreateVehicleUseCase_InvalidPlate(t *testing.T) {
	uc := application.NewCreateVehicleUseCase(&stubRepo{})
	tid := uuid.New()
	uid := uuid.New()

	_, err := uc.Execute(context.Background(), application.CreateVehicleInput{
		TenantID:          tid,
		UserID:            uid,
		LicensePlate:      "NOT-A-PLATE",
		PassengerCapacity: 10,
	})
	require.Error(t, err)
}

func TestCreateVehicleUseCase_InvalidCapacity(t *testing.T) {
	uc := application.NewCreateVehicleUseCase(&stubRepo{})
	tid := uuid.New()
	uid := uuid.New()

	_, err := uc.Execute(context.Background(), application.CreateVehicleInput{
		TenantID:          tid,
		UserID:            uid,
		LicensePlate:      "ABC1234",
		PassengerCapacity: 0,
	})
	require.Error(t, err)
}

func TestCreateVehicleUseCase_InvalidManufactureYear(t *testing.T) {
	uc := application.NewCreateVehicleUseCase(&stubRepo{})
	tid := uuid.New()
	uid := uuid.New()
	y := 1800

	_, err := uc.Execute(context.Background(), application.CreateVehicleInput{
		TenantID:          tid,
		UserID:            uid,
		LicensePlate:      "ABC1234",
		ManufactureYear:   &y,
		PassengerCapacity: 10,
	})
	require.Error(t, err)
}

func TestCreateVehicleUseCase_InvalidVehicleCategory(t *testing.T) {
	uc := application.NewCreateVehicleUseCase(&stubRepo{})
	tid := uuid.New()
	uid := uuid.New()
	cat := "truck"

	_, err := uc.Execute(context.Background(), application.CreateVehicleInput{
		TenantID:          tid,
		UserID:            uid,
		LicensePlate:      "ABC1234",
		PassengerCapacity: 10,
		VehicleCategory:   &cat,
	})
	require.Error(t, err)
}

func TestCreateVehicleUseCase_Success(t *testing.T) {
	repo := &stubRepo{}
	uc := application.NewCreateVehicleUseCase(repo)
	tid := uuid.New()
	uid := uuid.New()

	out, err := uc.Execute(context.Background(), application.CreateVehicleInput{
		TenantID:          tid,
		UserID:            uid,
		LicensePlate:      "abc-1234",
		PassengerCapacity: 44,
	})
	require.NoError(t, err)
	assert.Equal(t, tid, out.Vehicle.TenantID)
	assert.Equal(t, "ABC1234", out.Vehicle.LicensePlate)
	assert.Equal(t, 44, out.Vehicle.PassengerCapacity)
	assert.NotEqual(t, uuid.Nil, out.Vehicle.ID)
}
