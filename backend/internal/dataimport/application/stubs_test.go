package application_test

import (
	"context"

	"github.com/google/uuid"

	dataimportdomain "github.com/FlavioVilaca/tracking/internal/dataimport/domain"
	carrierdomain "github.com/FlavioVilaca/tracking/internal/carrier/domain"
	vehicledomain "github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

type vehicleRepoStub struct {
	getVehicle *vehicledomain.Vehicle
}

func (s *vehicleRepoStub) Create(_ context.Context, v *vehicledomain.Vehicle) error {
	if s.getVehicle == nil {
		s.getVehicle = v
	}
	return nil
}

func (s *vehicleRepoStub) GetByID(_ context.Context, _, id uuid.UUID) (*vehicledomain.Vehicle, error) {
	if s.getVehicle != nil && s.getVehicle.ID == id {
		return s.getVehicle, nil
	}
	return s.getVehicle, nil
}

func (s *vehicleRepoStub) List(_ context.Context, _ vehicledomain.VehicleFilter) ([]vehicledomain.Vehicle, int, error) {
	return nil, 0, nil
}

func (s *vehicleRepoStub) Update(_ context.Context, v *vehicledomain.Vehicle) error {
	s.getVehicle = v
	return nil
}

func (s *vehicleRepoStub) UpdateStatus(context.Context, uuid.UUID, uuid.UUID, vehicledomain.VehicleStatus) error {
	return nil
}

func (s *vehicleRepoStub) CountActivePlannedRoutes(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 0, nil
}

func (s *vehicleRepoStub) GetCarrierInTenant(context.Context, uuid.UUID, uuid.UUID) (string, error) {
	return "active", nil
}

type carrierRepoStub struct {
	getCarrier *carrierdomain.Carrier
}

func (s *carrierRepoStub) Create(_ context.Context, c *carrierdomain.Carrier) error {
	if s.getCarrier == nil {
		s.getCarrier = c
	}
	return nil
}

func (s *carrierRepoStub) GetByID(_ context.Context, _, id uuid.UUID) (*carrierdomain.Carrier, error) {
	if s.getCarrier != nil && s.getCarrier.ID == id {
		return s.getCarrier, nil
	}
	return s.getCarrier, nil
}

func (s *carrierRepoStub) List(_ context.Context, _ carrierdomain.CarrierFilter) ([]carrierdomain.Carrier, int, error) {
	return nil, 0, nil
}

func (s *carrierRepoStub) Update(_ context.Context, c *carrierdomain.Carrier) error {
	s.getCarrier = c
	return nil
}

func (s *carrierRepoStub) UpdateStatus(context.Context, uuid.UUID, uuid.UUID, carrierdomain.CarrierStatus) error {
	return nil
}

type fakeLookup struct {
	carrier   *dataimportdomain.CarrierLookup
	vehicle   *dataimportdomain.VehicleLookup
	driver    *dataimportdomain.DriverLookup
	passenger *dataimportdomain.PassengerLookup
	route     *dataimportdomain.RouteLookup
}

func (f *fakeLookup) FindCarrierByDocumentDigits(context.Context, uuid.UUID, string) (*dataimportdomain.CarrierLookup, error) {
	return f.carrier, nil
}

func (f *fakeLookup) FindVehicleByPlateDigits(context.Context, uuid.UUID, string) (*dataimportdomain.VehicleLookup, error) {
	return f.vehicle, nil
}

func (f *fakeLookup) FindDriverByDocumentDigits(context.Context, uuid.UUID, string) (*dataimportdomain.DriverLookup, error) {
	return f.driver, nil
}

func (f *fakeLookup) FindPassengerByDocumentDigits(context.Context, uuid.UUID, string) (*dataimportdomain.PassengerLookup, error) {
	return f.passenger, nil
}

func (f *fakeLookup) FindRouteByCode(context.Context, uuid.UUID, string) (*dataimportdomain.RouteLookup, error) {
	return f.route, nil
}
