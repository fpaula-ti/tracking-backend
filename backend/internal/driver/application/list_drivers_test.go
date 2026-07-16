package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/driver/application"
	"github.com/FlavioVilaca/tracking/internal/driver/domain"
)

func TestListDriversUseCase_Success(t *testing.T) {
	tid := uuid.New()
	active := domain.DriverStatusActive
	repo := &stubRepo{
		listDrivers: []domain.Driver{*sampleDriver(tid, uuid.New())},
		listTotal:   1,
	}
	uc := application.NewListDriversUseCase(repo)

	out, err := uc.Execute(context.Background(), tid, &active, nil, "search", 1, 20)
	require.NoError(t, err)
	assert.Len(t, out.Drivers, 1)
	assert.Equal(t, 1, out.Total)
}

func TestListDriversUseCase_RepoError(t *testing.T) {
	repo := &stubRepo{listErr: errors.New("list failed")}
	uc := application.NewListDriversUseCase(repo)

	_, err := uc.Execute(context.Background(), uuid.New(), nil, nil, "", 1, 20)
	require.Error(t, err)
}
