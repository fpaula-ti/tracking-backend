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

func TestPatchDriverStatusUseCase_InvalidStatus(t *testing.T) {
	uc := application.NewPatchDriverStatusUseCase(&stubRepo{})
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), domain.DriverStatus("bad"))
	require.Error(t, err)
}

func TestPatchDriverStatusUseCase_NotFound(t *testing.T) {
	repo := &stubRepo{getErr: &domain.DriverNotFoundError{}}
	uc := application.NewPatchDriverStatusUseCase(repo)
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), domain.DriverStatusInactive)
	require.Error(t, err)
}

func TestPatchDriverStatusUseCase_SameStatus(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{getDriver: sampleDriver(tid, did)}
	uc := application.NewPatchDriverStatusUseCase(repo)
	_, err := uc.Execute(context.Background(), tid, did, domain.DriverStatusActive)
	require.Error(t, err)
	var ist *domain.InvalidDriverStatusTransitionError
	assert.ErrorAs(t, err, &ist)
}

func TestPatchDriverStatusUseCase_InactiveWithWarning(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{
		getDriver:     sampleDriver(tid, did),
		plannedRoutes: 1,
	}
	uc := application.NewPatchDriverStatusUseCase(repo)
	out, err := uc.Execute(context.Background(), tid, did, domain.DriverStatusInactive)
	require.NoError(t, err)
	assert.Equal(t, domain.DriverStatusInactive, out.Driver.Status)
	assert.Contains(t, out.Warnings, "driver_has_active_planned_routes")
}

func TestPatchDriverStatusUseCase_Reactivate(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	d := sampleDriver(tid, did)
	d.Status = domain.DriverStatusInactive
	repo := &stubRepo{getDriver: d}
	uc := application.NewPatchDriverStatusUseCase(repo)
	out, err := uc.Execute(context.Background(), tid, did, domain.DriverStatusActive)
	require.NoError(t, err)
	assert.Equal(t, domain.DriverStatusActive, out.Driver.Status)
}

func TestPatchDriverStatusUseCase_PlannedRoutesError(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	repo := &stubRepo{
		getDriver:        sampleDriver(tid, did),
		plannedRoutesErr: errors.New("routes query failed"),
	}
	uc := application.NewPatchDriverStatusUseCase(repo)
	_, err := uc.Execute(context.Background(), tid, did, domain.DriverStatusInactive)
	require.Error(t, err)
}
