package application

import (
	"context"
	"errors"

	"github.com/google/uuid"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

// CreateRouteExecutionInput instantiates planned driver execution for the operational day envelope.
type CreateRouteExecutionInput struct {
	RouteID            uuid.UUID
	Direction          rexecd.RouteExecutionDirection
	EffectiveVehicleID uuid.UUID
	PublishedVersion   *int
}

// CreateRouteExecutionUseCase writes planned rows tied to the active journey.
type CreateRouteExecutionUseCase struct {
	jr       rexecd.JourneyRepository
	xr       rexecd.RouteExecutionRepository
	dr       rexecd.DriverReader
	vr       rexecd.VehicleReader
	routeGal rexecd.RouteOperabilityGate
	ts       rexecd.TenantStatusReader
}

// NewCreateRouteExecutionUseCase wires dependencies.
func NewCreateRouteExecutionUseCase(
	jr rexecd.JourneyRepository,
	xr rexecd.RouteExecutionRepository,
	dr rexecd.DriverReader,
	vr rexecd.VehicleReader,
	routeGal rexecd.RouteOperabilityGate,
	ts rexecd.TenantStatusReader,
) *CreateRouteExecutionUseCase {
	return &CreateRouteExecutionUseCase{
		jr: jr, xr: xr, dr: dr, vr: vr, routeGal: routeGal, ts: ts,
	}
}

// Execute persists a tenant-scoped planned execution requiring an active journey and operable route.
func (uc *CreateRouteExecutionUseCase) Execute(ctx context.Context, tenantID, actingUser uuid.UUID, in CreateRouteExecutionInput) (*rexecd.RouteExecution, error) {
	if err := ensureTenantActive(ctx, tenantID, uc.ts); err != nil {
		return nil, err
	}
	if !in.Direction.Valid() {
		return nil, errors.New("invalid direction")
	}

	driver, err := uc.dr.GetByUserID(ctx, tenantID, actingUser)
	if err != nil {
		return nil, err
	}
	if driver == nil {
		return nil, rexecd.DriverJWTNotLinkedError()
	}
	if driver.Status != "active" {
		return nil, rexecd.DriverInactiveBlockedError()
	}

	veh, err := uc.vr.GetByID(ctx, tenantID, in.EffectiveVehicleID)
	if err != nil {
		return nil, err
	}
	if veh == nil {
		return nil, rexecd.VehicleMissingError()
	}
	if veh.Status != "active" {
		return nil, rexecd.VehicleNotActiveBlockedError()
	}

	j, err := uc.jr.GetActiveForDriver(ctx, tenantID, driver.ID)
	if err != nil || j == nil {
		return nil, rexecd.ErrNoActiveJourneyForDriver()
	}

	if err := uc.routeGal.AssertOperableForExecutionStart(ctx, tenantID, in.RouteID); err != nil {
		return nil, err
	}

	row := rexecd.RouteExecution{
		ID:                    uuid.New(),
		TenantID:              tenantID,
		JourneyID:             j.ID,
		RouteID:               in.RouteID,
		OperationalDate:       j.OperationalDate,
		Direction:             in.Direction,
		EffectiveVehicleID:    in.EffectiveVehicleID,
		EffectiveDriverID:     driver.ID,
		Status:                rexecd.ExecPlanned,
		RoutePublishedVersion: in.PublishedVersion,
	}
	if err := uc.xr.InsertExecution(ctx, &row); err != nil {
		return nil, err
	}
	return uc.xr.GetByID(ctx, tenantID, row.ID)
}
