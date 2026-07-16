package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/vehicle/application"
	"github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

func TestListVehicleStatusHistoryUseCase_NotFound(t *testing.T) {
	repo := &stubRepo{historyErr: &domain.VehicleNotFoundError{}}
	uc := application.NewListVehicleStatusHistoryUseCase(repo)
	tid, vid := uuid.New(), uuid.New()

	_, err := uc.Execute(context.Background(), application.ListVehicleStatusHistoryInput{
		TenantID: tid, VehicleID: vid, Page: 1, Limit: 10,
	})
	require.Error(t, err)
	var nfe *domain.VehicleNotFoundError
	assert.ErrorAs(t, err, &nfe)
}

func TestListVehicleStatusHistoryUseCase_Success(t *testing.T) {
	tid, vid := uuid.New(), uuid.New()
	active := domain.VehicleStatusActive
	entry := domain.VehicleStatusChange{
		ID: uuid.New(), TenantID: tid, VehicleID: vid,
		FromStatus: nil, ToStatus: active,
		ChangedAt: time.Date(2026, 1, 2, 15, 0, 0, 0, time.UTC),
	}
	repo := &stubRepo{listHistory: []domain.VehicleStatusChange{entry}, historyTotal: 1}
	uc := application.NewListVehicleStatusHistoryUseCase(repo)

	out, err := uc.Execute(context.Background(), application.ListVehicleStatusHistoryInput{
		TenantID: tid, VehicleID: vid, Page: 1, Limit: 10,
	})
	require.NoError(t, err)
	assert.Len(t, out.Entries, 1)
	assert.Equal(t, 1, out.Total)
}
