package application_test

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/carrier/domain"
)

type stubRepo struct {
	createErr error

	getCarrier *domain.Carrier
	getErr     error

	listCarriers []domain.Carrier
	listTotal    int
	listErr      error

	updateErr       error
	updateStatusErr error
}

func (s *stubRepo) Create(_ context.Context, c *domain.Carrier) error {
	if s.createErr != nil {
		return s.createErr
	}
	s.getCarrier = c
	return nil
}

func (s *stubRepo) GetByID(_ context.Context, _, _ uuid.UUID) (*domain.Carrier, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	return s.getCarrier, nil
}

func (s *stubRepo) List(_ context.Context, _ domain.CarrierFilter) ([]domain.Carrier, int, error) {
	if s.listErr != nil {
		return nil, 0, s.listErr
	}
	return s.listCarriers, s.listTotal, nil
}

func (s *stubRepo) Update(_ context.Context, c *domain.Carrier) error {
	if s.updateErr != nil {
		return s.updateErr
	}
	s.getCarrier = c
	return nil
}

func (s *stubRepo) UpdateStatus(_ context.Context, _, _ uuid.UUID, to domain.CarrierStatus) error {
	if s.updateStatusErr != nil {
		return s.updateStatusErr
	}
	if s.getCarrier != nil {
		s.getCarrier.Status = to
	}
	return nil
}
