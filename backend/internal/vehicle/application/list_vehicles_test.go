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

func TestListVehiclesUseCase_InvalidStatusFilter(t *testing.T) {
	uc := application.NewListVehiclesUseCase(&stubRepo{})
	tid := uuid.New()
	st := domain.VehicleStatus("bogus")

	_, err := uc.Execute(context.Background(), application.ListVehiclesInput{
		TenantID: tid,
		Status:   &st,
	})
	require.Error(t, err)
}

func TestListVehiclesUseCase_Success(t *testing.T) {
	tid, vid := uuid.New(), uuid.New()
	v := domain.Vehicle{
		ID: vid, TenantID: tid, LicensePlate: "ABC1234", PassengerCapacity: 10,
		Status: domain.VehicleStatusActive,
	}
	repo := &stubRepo{listVehicles: []domain.Vehicle{v}, listTotal: 1}
	uc := application.NewListVehiclesUseCase(repo)

	out, err := uc.Execute(context.Background(), application.ListVehiclesInput{
		TenantID: tid, Page: 1, Limit: 20,
	})
	require.NoError(t, err)
	require.Len(t, out.Vehicles, 1)
	require.Equal(t, 1, out.Total)
}

func TestListVehiclesUseCase_RepoError(t *testing.T) {
	repo := &stubRepo{listErr: assert.AnError}
	uc := application.NewListVehiclesUseCase(repo)

	_, err := uc.Execute(context.Background(), application.ListVehiclesInput{
		TenantID: uuid.New(), Page: 1, Limit: 20,
	})
	require.Error(t, err)
}
