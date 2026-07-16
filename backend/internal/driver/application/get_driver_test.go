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

func TestGetDriverUseCase_Success(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{
		getDriver:     sampleDriver(tid, did),
		plannedRoutes: 2,
	}
	uc := application.NewGetDriverUseCase(repo)

	d, n, err := uc.Execute(context.Background(), tid, did)
	require.NoError(t, err)
	assert.Equal(t, did, d.ID)
	assert.Equal(t, 2, n)
}

func TestGetDriverUseCase_NotFound(t *testing.T) {
	repo := &stubRepo{getErr: &domain.DriverNotFoundError{}}
	uc := application.NewGetDriverUseCase(repo)

	_, _, err := uc.Execute(context.Background(), uuid.New(), uuid.New())
	require.Error(t, err)
	var nfe *domain.DriverNotFoundError
	assert.ErrorAs(t, err, &nfe)
}

func TestGetDriverUseCase_PlannedRoutesError(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{
		getDriver:        sampleDriver(tid, did),
		plannedRoutesErr: errors.New("db down"),
	}
	uc := application.NewGetDriverUseCase(repo)

	_, _, err := uc.Execute(context.Background(), tid, did)
	require.Error(t, err)
}
