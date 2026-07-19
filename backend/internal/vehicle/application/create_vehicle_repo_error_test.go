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

func TestCreateVehicleUseCase_RepoDuplicatePlate(t *testing.T) {
	repo := &stubRepo{createErr: &domain.DuplicateLicensePlateError{Plate: "ABC1234"}}
	uc := application.NewCreateVehicleUseCase(repo)

	_, err := uc.Execute(context.Background(), application.CreateVehicleInput{
		TenantID:          uuid.New(),
		CarrierID:         uuid.New(),
		LicensePlate:      "ABC1234",
		PassengerCapacity: 10,
	})
	require.Error(t, err)
	var dup *domain.DuplicateLicensePlateError
	assert.ErrorAs(t, err, &dup)
}
