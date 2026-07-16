package infrastructure

import (
	"context"

	"github.com/google/uuid"

	costd "github.com/FlavioVilaca/tracking/internal/cost/domain"
	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

// DriverFuelVehicleResolver implements costdomain.DriverFuelVehicleResolver using module 09 stores.
type DriverFuelVehicleResolver struct {
	jr rexecd.JourneyRepository
	xr rexecd.RouteExecutionRepository
}

// NewDriverFuelVehicleResolver wires journey + execution reads for RN-12.7 (vehicle from server).
func NewDriverFuelVehicleResolver(jr rexecd.JourneyRepository, xr rexecd.RouteExecutionRepository) *DriverFuelVehicleResolver {
	return &DriverFuelVehicleResolver{jr: jr, xr: xr}
}

// ResolveVehicleForDriverFuelLog resolves vehicle_id: in_progress execution first, else latest execution on active journey.
func (r *DriverFuelVehicleResolver) ResolveVehicleForDriverFuelLog(ctx context.Context, tenantID, driverID uuid.UUID) (uuid.UUID, error) {
	if r == nil || r.jr == nil || r.xr == nil {
		return uuid.Nil, costd.ErrNoOperationalVehicle
	}
	j, err := r.jr.GetActiveForDriver(ctx, tenantID, driverID)
	if err != nil {
		return uuid.Nil, err
	}
	if j == nil {
		return uuid.Nil, costd.ErrNoActiveJourney
	}
	ex, err := r.xr.GetInProgressForJourney(ctx, tenantID, j.ID)
	if err != nil {
		return uuid.Nil, err
	}
	if ex != nil {
		return ex.EffectiveVehicleID, nil
	}
	latest, err := r.xr.GetLatestForJourney(ctx, tenantID, j.ID)
	if err != nil {
		return uuid.Nil, err
	}
	if latest != nil {
		return latest.EffectiveVehicleID, nil
	}
	return uuid.Nil, costd.ErrNoOperationalVehicle
}
