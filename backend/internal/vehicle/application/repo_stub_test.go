package application_test

import (
	"context"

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

	countRoutes int
	countErr    error

	carrierStatus string
	carrierErr    error
}

func (s *stubRepo) Create(_ context.Context, _ *domain.Vehicle) error {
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

func (s *stubRepo) UpdateStatus(_ context.Context, _, _ uuid.UUID, to domain.VehicleStatus) error {
	if s.updateStatusErr != nil {
		return s.updateStatusErr
	}
	if s.getVehicle != nil {
		s.getVehicle.Status = to
	}
	return nil
}

func (s *stubRepo) CountActivePlannedRoutes(_ context.Context, _, _ uuid.UUID) (int, error) {
	if s.countErr != nil {
		return 0, s.countErr
	}
	return s.countRoutes, nil
}

func (s *stubRepo) GetCarrierInTenant(_ context.Context, _, _ uuid.UUID) (string, error) {
	if s.carrierErr != nil {
		return "", s.carrierErr
	}
	if s.carrierStatus == "" {
		return "active", nil
	}
	return s.carrierStatus, nil
}
