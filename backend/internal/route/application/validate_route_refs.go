package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

func validateRouteAssignments(
	ctx context.Context,
	tenantID, vehicleID, driverID uuid.UUID,
	repo domain.RouteRepository,
	vehicle domain.VehicleReader,
	driver domain.DriverReader,
	tenantDest domain.TenantDestinationReader,
) error {
	if err := repo.ValidateRouteAssignments(ctx, tenantID, vehicleID, driverID); err != nil {
		return err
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
