package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

func validateRouteAssignments(
	ctx context.Context,
	tenantID, carrierID, vehicleID, driverID uuid.UUID,
	repo domain.RouteRepository,
	carrier domain.CarrierReader,
	vehicle domain.VehicleReader,
	driver domain.DriverReader,
	tenantDest domain.TenantDestinationReader,
) error {
	if err := repo.ValidateRouteAssignments(ctx, tenantID, carrierID, vehicleID, driverID); err != nil {
		return err
	}
	_, cStatus, err := carrier.GetCarrierNameAndStatus(ctx, tenantID, carrierID)
	if err != nil {
		return err
	}
	if cStatus != "active" {
		return &domain.CarrierInactiveError{}
	}
	vehCarrierID, err := vehicle.GetVehicleCarrierID(ctx, tenantID, vehicleID)
	if err != nil {
		return err
	}
	if vehCarrierID != carrierID {
		return &domain.VehicleCarrierMismatchError{}
	}
	_, vStatus, err := vehicle.GetVehicleCapacityAndStatus(ctx, tenantID, vehicleID)
	if err != nil {
		return err
	}
	if vStatus != "active" {
		return &domain.VehicleUnavailableError{}
	}
	dStatus, err := driver.GetDriverStatus(ctx, tenantID, driverID)
	if err != nil {
		return err
	}
	if dStatus != "active" {
		return &domain.DriverInactiveError{}
	}
	_, _, tStatus, err := tenantDest.GetDestination(ctx, tenantID)
	if err != nil {
		return err
	}
	if tStatus != "active" {
		return &domain.TenantSuspendedError{}
	}
	return nil
}
