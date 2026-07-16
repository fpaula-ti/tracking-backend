package application

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	platdb "github.com/FlavioVilaca/tracking/internal/platform/database"
	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

// PostExecutionEventInput is the driver's sync payload for execution_events.
type PostExecutionEventInput struct {
	ClientEventID    uuid.UUID
	DeviceOccurredAt time.Time
	EventType        rexecd.ExecutionEventType
	PassengerID      *uuid.UUID
	PickupPointID    *uuid.UUID
	Payload          []byte
}

// PostExecutionEventUseCase appends operational events idempotently and advances execution status when applicable.
type PostExecutionEventUseCase struct {
	tx              platdb.TxManager
	jr              rexecd.JourneyRepository
	xr              rexecd.RouteExecutionRepository
	ev              rexecd.ExecutionEventRepository
	dr              rexecd.DriverReader
	ts              rexecd.TenantStatusReader
	pub             rexecd.RoutePublishedSnapshotReader
	pp              rexecd.PassengerPickupReader
	gal             rexecd.RouteOperabilityGate
	metricsNotifier rexecd.TelemetryMetricsNotifier
}

// PostExecutionEventOption configures optional dependencies.
type PostExecutionEventOption func(*PostExecutionEventUseCase)

// WithTelemetryMetricsNotifier wires async GPS km computation after route_end / vehicle_breakdown.
func WithTelemetryMetricsNotifier(n rexecd.TelemetryMetricsNotifier) PostExecutionEventOption {
	return func(uc *PostExecutionEventUseCase) {
		uc.metricsNotifier = n
	}
}

// NewPostExecutionEventUseCase wires dependencies for RN-09.1–RN-09.5 and RN-17.5 (journey envelope before route_start).
func NewPostExecutionEventUseCase(
	tx platdb.TxManager,
	jr rexecd.JourneyRepository,
	xr rexecd.RouteExecutionRepository,
	ev rexecd.ExecutionEventRepository,
	dr rexecd.DriverReader,
	ts rexecd.TenantStatusReader,
	pub rexecd.RoutePublishedSnapshotReader,
	pp rexecd.PassengerPickupReader,
	gal rexecd.RouteOperabilityGate,
	opts ...PostExecutionEventOption,
) *PostExecutionEventUseCase {
	uc := &PostExecutionEventUseCase{
		tx: tx, jr: jr, xr: xr, ev: ev, dr: dr, ts: ts, pub: pub, pp: pp, gal: gal,
	}
	for _, o := range opts {
		o(uc)
	}
	return uc
}

// Execute persists an execution event once per client_event_id and returns Created=true on first insertion.
func (uc *PostExecutionEventUseCase) Execute(ctx context.Context, tenantID, userID, routeExecID uuid.UUID, in PostExecutionEventInput) (*rexecd.ExecutionEvent, bool, *rexecd.RouteExecution, error) {
	if err := ensureTenantActive(ctx, tenantID, uc.ts); err != nil {
		return nil, false, nil, err
	}
	evType := in.EventType.Normalize()
	if !evType.Valid() {
		return nil, false, nil, rexecd.InvalidExecutionTransitionError("unknown event_type")
	}
	in.EventType = evType

	driver, err := uc.dr.GetByUserID(ctx, tenantID, userID)
	if err != nil {
		return nil, false, nil, err
	}
	if driver == nil {
		return nil, false, nil, rexecd.DriverJWTNotLinkedError()
	}

	if prev, ferr := uc.ev.FindByClientEventID(ctx, tenantID, in.ClientEventID); ferr != nil {
		return nil, false, nil, ferr
	} else if prev != nil {
		if prev.EventType != in.EventType {
			return nil, false, nil, rexecd.ClientEventReuseConflictError()
		}
		prevRE := uuid.Nil
		if prev.RouteExecutionID != nil {
			prevRE = *prev.RouteExecutionID
		}
		if prevRE != routeExecID {
			return nil, false, nil, rexecd.ClientEventReuseConflictError()
		}
		ex, err := uc.xr.GetByID(ctx, tenantID, routeExecID)
		return prev, false, ex, err
	}

	ex, err := uc.xr.GetByID(ctx, tenantID, routeExecID)
	if err != nil {
		return nil, false, nil, err
	}
	if ex == nil {
		return nil, false, nil, rexecd.RouteExecutionNotFoundError()
	}
	if ex.EffectiveDriverID != driver.ID {
		return nil, false, nil, rexecd.ForbiddenExecutionOwnershipError()
	}
	if ex.Status == rexecd.ExecCancelled || ex.Status == rexecd.ExecCompleted {
		return nil, false, nil, rexecd.InvalidExecutionTransitionError("route execution finished")
	}

	activeJourney, err := uc.jr.GetActiveForDriver(ctx, tenantID, driver.ID)
	if err != nil {
		return nil, false, nil, err
	}
	if activeJourney == nil || activeJourney.ID != ex.JourneyID {
		if in.EventType == rexecd.EventRouteStart {
			return nil, false, nil, rexecd.ErrJourneyRequiredBeforeRouteStart()
		}
		return nil, false, nil, rexecd.ErrNoActiveJourneyForDriver()
	}

	var payloadRM json.RawMessage
	if len(in.Payload) > 0 {
		payloadRM = json.RawMessage(in.Payload)
	}

	jid := ex.JourneyID
	reid := ex.ID

	var saved *rexecd.ExecutionEvent
	var patched *rexecd.RouteExecution

	switch in.EventType {
	case rexecd.EventRouteStart:
		saved, patched, err = uc.doRouteStart(ctx, tenantID, ex, &jid, &reid, payloadRM, in)
	case rexecd.EventRouteEnd:
		saved, patched, err = uc.doRouteEnd(ctx, tenantID, ex, &jid, &reid, payloadRM, in)
	case rexecd.EventVehicleBreakdown:
		saved, patched, err = uc.doVehicleBreakdown(ctx, tenantID, ex, &jid, &reid, payloadRM, in)
	case rexecd.EventPassengerBoarded, rexecd.EventPassengerAbsent:
		saved, patched, err = uc.doPassenger(ctx, tenantID, ex, &jid, &reid, payloadRM, in)
	case rexecd.EventStopCompleted, rexecd.EventNote:
		saved, patched, err = uc.doPassive(ctx, tenantID, ex, &jid, &reid, payloadRM, in)
	default:
		return nil, false, nil, rexecd.InvalidExecutionTransitionError("unsupported event_type")
	}
	if err != nil {
		return nil, false, nil, err
	}
	if uc.metricsNotifier != nil && patched != nil {
		switch in.EventType {
		case rexecd.EventRouteEnd, rexecd.EventVehicleBreakdown:
			uc.metricsNotifier.EnqueueRouteExecutionEnded(ctx, tenantID, patched.ID)
		}
	}
	return saved, true, patched, nil
}

func evRow(uid uuid.UUID, tenant uuid.UUID, j *uuid.UUID, e *uuid.UUID, typ rexecd.ExecutionEventType, payload json.RawMessage, cid uuid.UUID, at time.Time,
	pass, pickup *uuid.UUID) rexecd.ExecutionEvent {
	return rexecd.ExecutionEvent{
		ID:               uid,
		TenantID:         tenant,
		JourneyID:        j,
		RouteExecutionID: e,
		EventType:        typ,
		PassengerID:      pass,
		PickupPointID:    pickup,
		Payload:          payload,
		ClientEventID:    cid,
		DeviceOccurredAt: at,
	}
}

func (uc *PostExecutionEventUseCase) doRouteStart(ctx context.Context, tenantID uuid.UUID, ex *rexecd.RouteExecution, jid, rid *uuid.UUID, payload json.RawMessage, in PostExecutionEventInput) (*rexecd.ExecutionEvent, *rexecd.RouteExecution, error) {
	if ex.Status != rexecd.ExecPlanned && ex.Status != rexecd.ExecAwaitingDriver {
		return nil, nil, rexecd.InvalidExecutionTransitionError("route_start invalid for status %s", string(ex.Status))
	}
	if err := uc.gal.AssertOperableForExecutionStart(ctx, tenantID, ex.RouteID); err != nil {
		return nil, nil, err
	}
	var snap int
	if ex.RoutePublishedVersion != nil {
		snap = *ex.RoutePublishedVersion
	} else {
		v, err := uc.pub.GetPublishedVersion(ctx, tenantID, ex.RouteID)
		if err != nil {
			return nil, nil, err
		}
		snap = v
	}
	startTs := in.DeviceOccurredAt

	var saved *rexecd.ExecutionEvent
	var outExec *rexecd.RouteExecution
	err := uc.tx.WithTx(ctx, func(txCtx context.Context) error {
		ev := evRow(uuid.New(), tenantID, jid, rid, rexecd.EventRouteStart, payload, in.ClientEventID, in.DeviceOccurredAt, nil, nil)
		if err := uc.ev.InsertEvent(txCtx, &ev); err != nil {
			return err
		}
		savedCopy := ev
		saved = &savedCopy

		upd := rexecd.RouteExecutionUpdate{
			Status:                   rexecd.ExecInProgress,
			SetStartedAt:             true,
			StartedAt:                &startTs,
			SetRoutePublishedVersion: true,
			RoutePublishedVersion:    &snap,
		}
		patched, err := uc.xr.PatchExecution(txCtx, tenantID, ex.ID, upd)
		if err != nil {
			return err
		}
		outExec = patched
		return nil
	})
	return saved, outExec, err
}

func (uc *PostExecutionEventUseCase) doRouteEnd(ctx context.Context, tenantID uuid.UUID, ex *rexecd.RouteExecution, jid, rid *uuid.UUID, payload json.RawMessage, in PostExecutionEventInput) (*rexecd.ExecutionEvent, *rexecd.RouteExecution, error) {
	if ex.Status != rexecd.ExecInProgress {
		return nil, nil, rexecd.InvalidExecutionTransitionError("route_end requires in_progress")
	}
	endTs := in.DeviceOccurredAt
	var saved *rexecd.ExecutionEvent
	var outExec *rexecd.RouteExecution
	err := uc.tx.WithTx(ctx, func(txCtx context.Context) error {
		ev := evRow(uuid.New(), tenantID, jid, rid, rexecd.EventRouteEnd, payload, in.ClientEventID, in.DeviceOccurredAt, nil, nil)
		if err := uc.ev.InsertEvent(txCtx, &ev); err != nil {
			return err
		}
		sCopy := ev
		saved = &sCopy
		upd := rexecd.RouteExecutionUpdate{
			Status:     rexecd.ExecCompleted,
			SetEndedAt: true,
			EndedAt:    &endTs,
		}
		patched, err := uc.xr.PatchExecution(txCtx, tenantID, ex.ID, upd)
		if err != nil {
			return err
		}
		outExec = patched
		return nil
	})
	return saved, outExec, err
}

func (uc *PostExecutionEventUseCase) doVehicleBreakdown(ctx context.Context, tenantID uuid.UUID, ex *rexecd.RouteExecution, jid, rid *uuid.UUID, payload json.RawMessage, in PostExecutionEventInput) (*rexecd.ExecutionEvent, *rexecd.RouteExecution, error) {
	if ex.Status != rexecd.ExecInProgress {
		return nil, nil, rexecd.InvalidExecutionTransitionError("vehicle_breakdown requires in_progress")
	}
	endTs := in.DeviceOccurredAt
	var saved *rexecd.ExecutionEvent
	var outExec *rexecd.RouteExecution
	err := uc.tx.WithTx(ctx, func(txCtx context.Context) error {
		ev := evRow(uuid.New(), tenantID, jid, rid, rexecd.EventVehicleBreakdown, payload, in.ClientEventID, in.DeviceOccurredAt, nil, nil)
		if err := uc.ev.InsertEvent(txCtx, &ev); err != nil {
			return err
		}
		sc := ev
		saved = &sc
		upd := rexecd.RouteExecutionUpdate{
			Status:     rexecd.ExecInterruptedContingency,
			SetEndedAt: true,
			EndedAt:    &endTs,
		}
		patched, err := uc.xr.PatchExecution(txCtx, tenantID, ex.ID, upd)
		if err != nil {
			return err
		}
		outExec = patched
		return nil
	})
	return saved, outExec, err
}

func (uc *PostExecutionEventUseCase) doPassive(ctx context.Context, tenantID uuid.UUID, ex *rexecd.RouteExecution, jid, rid *uuid.UUID, payload json.RawMessage, in PostExecutionEventInput) (*rexecd.ExecutionEvent, *rexecd.RouteExecution, error) {
	if ex.Status != rexecd.ExecInProgress {
		return nil, nil, rexecd.InvalidExecutionTransitionError("%s requires in_progress", string(in.EventType))
	}
	ev := evRow(uuid.New(), tenantID, jid, rid, in.EventType, payload, in.ClientEventID, in.DeviceOccurredAt, nil, nil)
	if err := uc.ev.InsertEvent(ctx, &ev); err != nil {
		return nil, nil, err
	}
	return &ev, ex, nil
}

func (uc *PostExecutionEventUseCase) doPassenger(ctx context.Context, tenantID uuid.UUID, ex *rexecd.RouteExecution, jid, rid *uuid.UUID, payload json.RawMessage, in PostExecutionEventInput) (*rexecd.ExecutionEvent, *rexecd.RouteExecution, error) {
	if ex.Status != rexecd.ExecInProgress {
		return nil, nil, rexecd.InvalidExecutionTransitionError("boarding events require in_progress")
	}
	if in.PassengerID == nil {
		return nil, nil, rexecd.InvalidExecutionTransitionError("passenger_id required")
	}
	proute, err := uc.pp.GetPassengerRouteID(ctx, tenantID, *in.PassengerID)
	if err != nil || proute != ex.RouteID {
		return nil, nil, rexecd.InvalidExecutionTransitionError("passenger not on route")
	}
	if in.PickupPointID != nil {
		ok, err := uc.pp.PickupBelongsToRoute(ctx, tenantID, *in.PickupPointID, ex.RouteID)
		if err != nil || !ok {
			return nil, nil, rexecd.InvalidExecutionTransitionError("pickup_point invalid for route")
		}
	}
	ev := evRow(uuid.New(), tenantID, jid, rid, in.EventType, payload, in.ClientEventID, in.DeviceOccurredAt, in.PassengerID, in.PickupPointID)
	if err := uc.ev.InsertEvent(ctx, &ev); err != nil {
		return nil, nil, err
	}
	return &ev, ex, nil
}
