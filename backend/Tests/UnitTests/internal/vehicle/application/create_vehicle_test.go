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

func TestCreateVehicleUseCase_InvalidPlate(t *testing.T) {
	uc := application.NewCreateVehicleUseCase(&stubRepo{})
	tid := uuid.New()
	cid := uuid.New()

	_, err := uc.Execute(context.Background(), application.CreateVehicleInput{
		TenantID:          tid,
		CarrierID:         cid,
		LicensePlate:      "NOT-A-PLATE",
		PassengerCapacity: 10,
	})
	require.Error(t, err)
}

func TestCreateVehicleUseCase_MissingCarrier(t *testing.T) {
	uc := application.NewCreateVehicleUseCase(&stubRepo{})

	_, err := uc.Execute(context.Background(), application.CreateVehicleInput{
		TenantID:          uuid.New(),
		LicensePlate:      "ABC1234",
		PassengerCapacity: 10,
	})
	require.Error(t, err)
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "carrier_id", ve.Field)
}

func TestCreateVehicleUseCase_InvalidCapacity(t *testing.T) {
	uc := application.NewCreateVehicleUseCase(&stubRepo{})

	_, err := uc.Execute(context.Background(), application.CreateVehicleInput{
		TenantID:          uuid.New(),
		CarrierID:         uuid.New(),
		LicensePlate:      "ABC1234",
		PassengerCapacity: 0,
	})
	require.Error(t, err)
}

func TestCreateVehicleUseCase_InvalidManufactureYear(t *testing.T) {
	uc := application.NewCreateVehicleUseCase(&stubRepo{})
	y := 1800

	_, err := uc.Execute(context.Background(), application.CreateVehicleInput{
		TenantID:          uuid.New(),
		CarrierID:         uuid.New(),
		LicensePlate:      "ABC1234",
		ManufactureYear:   &y,
		PassengerCapacity: 10,
	})
	require.Error(t, err)
}

func TestCreateVehicleUseCase_InvalidVehicleCategory(t *testing.T) {
	uc := application.NewCreateVehicleUseCase(&stubRepo{})
	cat := "truck"

	_, err := uc.Execute(context.Background(), application.CreateVehicleInput{
		TenantID:          uuid.New(),
		CarrierID:         uuid.New(),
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
	cid := uuid.New()

	out, err := uc.Execute(context.Background(), application.CreateVehicleInput{
		TenantID:          tid,
		CarrierID:         cid,
		LicensePlate:      "abc-1234",
		PassengerCapacity: 44,
	})
	require.NoError(t, err)
	assert.Equal(t, tid, out.Vehicle.TenantID)
	assert.Equal(t, cid, out.Vehicle.CarrierID)
	assert.Equal(t, "ABC1234", out.Vehicle.LicensePlate)
	assert.Equal(t, 44, out.Vehicle.PassengerCapacity)
	assert.NotEqual(t, uuid.Nil, out.Vehicle.ID)
}

func TestCreateVehicleUseCase_InactiveCarrierWarning(t *testing.T) {
	repo := &stubRepo{carrierStatus: "inactive"}
	uc := application.NewCreateVehicleUseCase(repo)

	out, err := uc.Execute(context.Background(), application.CreateVehicleInput{
		TenantID:          uuid.New(),
		CarrierID:         uuid.New(),
		LicensePlate:      "ABC1234",
		PassengerCapacity: 10,
	})
	require.NoError(t, err)
	assert.Contains(t, out.Warnings, "carrier_inactive")
}

func TestCreateVehicleUseCase_CarrierNotFound(t *testing.T) {
	repo := &stubRepo{carrierErr: &domain.CarrierNotFoundError{}}
	uc := application.NewCreateVehicleUseCase(repo)

	_, err := uc.Execute(context.Background(), application.CreateVehicleInput{
		TenantID:          uuid.New(),
		CarrierID:         uuid.New(),
		LicensePlate:      "ABC1234",
		PassengerCapacity: 10,
	})
	require.Error(t, err)
	var cnf *domain.CarrierNotFoundError
	assert.ErrorAs(t, err, &cnf)
}
