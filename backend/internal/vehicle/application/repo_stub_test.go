package application_test

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

// stubRepo is a test double for domain.Repository (only override fields used per test).
type stubRepo struct {
	createErr error

	getVehicle *domain.Vehicle
	getErr     error

	listVehicles []domain.Vehicle
	listTotal    int
	listErr      error

	updateErr error

	updateStatusErr error

	listHistory  []domain.VehicleStatusChange
	historyTotal int
	historyErr   error

	countRoutes int
	countErr    error

	hasActiveFC    bool
	hasActiveFCErr error

	listFixed    []domain.VehicleFixedCost
	listFixedErr error

	getFixed *domain.VehicleFixedCost
	getFCErr error

	createFCErr  error
	updateFCErr  error
	terminateErr error
}

func (s *stubRepo) CreateWithBootstrapHistory(_ context.Context, _ *domain.Vehicle, _ uuid.UUID) error {
	return s.createErr
}

func (s *stubRepo) GetByID(_ context.Context, _, _ uuid.UUID) (*domain.Vehicle, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	return s.getVehicle, nil
}

func (s *stubRepo) List(_ context.Context, _ domain.VehicleFilter) ([]domain.Vehicle, int, error) {
	if s.listErr != nil {
		return nil, 0, s.listErr
	}
	return s.listVehicles, s.listTotal, nil
}

func (s *stubRepo) Update(_ context.Context, _ *domain.Vehicle) error {
	return s.updateErr
}

func (s *stubRepo) UpdateStatusWithHistory(_ context.Context, _, _ uuid.UUID, to domain.VehicleStatus, _ uuid.UUID, _, _ *string) error {
	if s.updateStatusErr != nil {
		return s.updateStatusErr
	}
	if s.getVehicle != nil {
		s.getVehicle.Status = to
	}
	return nil
}

func (s *stubRepo) ListStatusHistory(_ context.Context, _ domain.HistoryFilter) ([]domain.VehicleStatusChange, int, error) {
	if s.historyErr != nil {
		return nil, 0, s.historyErr
	}
	return s.listHistory, s.historyTotal, nil
}

func (s *stubRepo) CountActivePlannedRoutes(_ context.Context, _, _ uuid.UUID) (int, error) {
	if s.countErr != nil {
		return 0, s.countErr
	}
	return s.countRoutes, nil
}

func (s *stubRepo) HasActiveFixedCosts(_ context.Context, _, _ uuid.UUID) (bool, error) {
	if s.hasActiveFCErr != nil {
		return false, s.hasActiveFCErr
	}
	return s.hasActiveFC, nil
}

func (s *stubRepo) CreateFixedCost(_ context.Context, _ *domain.VehicleFixedCost) error {
	return s.createFCErr
}

func (s *stubRepo) GetFixedCostByID(_ context.Context, _, _ uuid.UUID) (*domain.VehicleFixedCost, error) {
	if s.getFCErr != nil {
		return nil, s.getFCErr
	}
	return s.getFixed, nil
}

func (s *stubRepo) ListFixedCostsByVehicle(_ context.Context, _, _ uuid.UUID, _ bool) ([]domain.VehicleFixedCost, error) {
	return s.listFixed, s.listFixedErr
}

func (s *stubRepo) UpdateFixedCost(_ context.Context, fc *domain.VehicleFixedCost) error {
	if s.updateFCErr != nil {
		return s.updateFCErr
	}
	// Allow GetFixedCostByID after Update to see the same row the use case persisted.
	s.getFixed = fc
	return nil
}

func (s *stubRepo) TerminateFixedCost(_ context.Context, _, _ uuid.UUID, _ time.Time) error {
	return s.terminateErr
}
