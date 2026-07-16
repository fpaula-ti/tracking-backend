package application_test

import (
	"context"
	"time"

	"github.com/google/uuid"

	dataimportdomain "github.com/FlavioVilaca/tracking/internal/dataimport/domain"
	vehicledomain "github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

type vehicleRepoStub struct {
	getVehicle *vehicledomain.Vehicle
}

func (s *vehicleRepoStub) CreateWithBootstrapHistory(_ context.Context, v *vehicledomain.Vehicle, _ uuid.UUID) error {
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

func (s *vehicleRepoStub) UpdateStatusWithHistory(context.Context, uuid.UUID, uuid.UUID, vehicledomain.VehicleStatus, uuid.UUID, *string, *string) error {
	return nil
}

func (s *vehicleRepoStub) ListStatusHistory(context.Context, vehicledomain.HistoryFilter) ([]vehicledomain.VehicleStatusChange, int, error) {
	return nil, 0, nil
}

func (s *vehicleRepoStub) CountActivePlannedRoutes(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 0, nil
}

func (s *vehicleRepoStub) HasActiveFixedCosts(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return false, nil
}

func (s *vehicleRepoStub) CreateFixedCost(context.Context, *vehicledomain.VehicleFixedCost) error {
	return nil
}

func (s *vehicleRepoStub) GetFixedCostByID(context.Context, uuid.UUID, uuid.UUID) (*vehicledomain.VehicleFixedCost, error) {
	return nil, nil
}

func (s *vehicleRepoStub) ListFixedCostsByVehicle(context.Context, uuid.UUID, uuid.UUID, bool) ([]vehicledomain.VehicleFixedCost, error) {
	return nil, nil
}

func (s *vehicleRepoStub) UpdateFixedCost(context.Context, *vehicledomain.VehicleFixedCost) error {
	return nil
}

func (s *vehicleRepoStub) TerminateFixedCost(context.Context, uuid.UUID, uuid.UUID, time.Time) error {
	return nil
}

type fakeLookup struct {
	vehicle   *dataimportdomain.VehicleLookup
	driver    *dataimportdomain.DriverLookup
	passenger *dataimportdomain.PassengerLookup
	route     *dataimportdomain.RouteLookup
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

func (f *fakeLookup) FindRouteByCodeAndClient(context.Context, uuid.UUID, uuid.UUID, string) (*dataimportdomain.RouteLookup, error) {
	return f.route, nil
}
