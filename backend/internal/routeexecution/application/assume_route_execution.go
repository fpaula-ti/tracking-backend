package application

import (
	"context"

	"github.com/google/uuid"

	platdb "github.com/FlavioVilaca/tracking/internal/platform/database"
	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

// AssumeRouteExecutionInput optional vehicle override while resuming contingency.
type AssumeRouteExecutionInput struct {
	EffectiveVehicleID *uuid.UUID
}

// AssumeRouteExecutionUseCase creates a continuation planned execution after interrupted_contingency.
type AssumeRouteExecutionUseCase struct {
	tx platdb.TxManager
	jr rexecd.JourneyRepository
	xr rexecd.RouteExecutionRepository
	dr rexecd.DriverReader
	vr rexecd.VehicleReader
	ts rexecd.TenantStatusReader
}

// NewAssumeRouteExecutionUseCase constructs UC.
func NewAssumeRouteExecutionUseCase(
	tx platdb.TxManager,
	jr rexecd.JourneyRepository,
	xr rexecd.RouteExecutionRepository,
	dr rexecd.DriverReader,
	vr rexecd.VehicleReader,
	ts rexecd.TenantStatusReader,
) *AssumeRouteExecutionUseCase {
	return &AssumeRouteExecutionUseCase{tx: tx, jr: jr, xr: xr, dr: dr, vr: vr, ts: ts}
}

// Execute allocates a continuation row bounded to caller's active journey (RN-09.8).
func (uc *AssumeRouteExecutionUseCase) Execute(ctx context.Context, tenantID, actingUser uuid.UUID, originExecutionID uuid.UUID, in AssumeRouteExecutionInput) (*rexecd.RouteExecution, error) {
	if err := ensureTenantActive(ctx, tenantID, uc.ts); err != nil {
		return nil, err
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
	activeJourney, err := uc.jr.GetActiveForDriver(ctx, tenantID, driver.ID)
	if err != nil || activeJourney == nil {
		return nil, rexecd.ErrNoActiveJourneyForDriver()
	}

	var inserted *rexecd.RouteExecution
	err = uc.tx.WithTx(ctx, func(txCtx context.Context) error {
		origin, err := uc.xr.GetByID(txCtx, tenantID, originExecutionID)
		if err != nil {
			return err
		}
		if origin == nil {
			return rexecd.RouteExecutionNotFoundError()
		}
		if origin.Status != rexecd.ExecInterruptedContingency {
			return rexecd.InvalidExecutionTransitionError("execution is not in interrupted_contingency")
		}
		if !datesEqualUTC(activeJourney.OperationalDate, origin.OperationalDate) {
			return rexecd.OperationalMismatchError("operational envelope mismatch between journey and interrupted execution")
		}
		cont, err := uc.xr.HasContinuationInFlight(txCtx, tenantID, origin.ID)
		if err != nil {
			return err
		}
		if cont {
			return rexecd.ContingencyAlreadyAssumedError()
		}

		vid := origin.EffectiveVehicleID
		if in.EffectiveVehicleID != nil {
			vid = *in.EffectiveVehicleID
		}
		vb, err := uc.vr.GetByID(txCtx, tenantID, vid)
		if err != nil {
			return err
		}
		if vb == nil {
			return rexecd.VehicleMissingError()
		}
		if vb.Status != "active" {
			return rexecd.VehicleNotActiveBlockedError()
		}

		contID := origin.ID
		row := rexecd.RouteExecution{
			ID:                    uuid.New(),
			TenantID:              tenantID,
			JourneyID:             activeJourney.ID,
			RouteID:               origin.RouteID,
			OperationalDate:       origin.OperationalDate,
			Direction:             origin.Direction,
			EffectiveVehicleID:    vid,
			EffectiveDriverID:     driver.ID,
			Status:                rexecd.ExecPlanned,
			RoutePublishedVersion: origin.RoutePublishedVersion,
			ContingenciaRef:       &contID,
		}
		if err := uc.xr.InsertExecution(txCtx, &row); err != nil {
			return err
		}
		got, err := uc.xr.GetByID(txCtx, tenantID, row.ID)
		inserted = got
		return err
	})
	return inserted, err
}
