package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	platdb "github.com/FlavioVilaca/tracking/internal/platform/database"
	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

// EndJourneyInput closes the driver's active envelope.
type EndJourneyInput struct {
	EndedAt       time.Time
	EndLat        *float64
	EndLng        *float64
	ClientEventID *uuid.UUID
}

// EndJourneyUseCase terminates an active journey.
type EndJourneyUseCase struct {
	tx              platdb.TxManager
	jr              rexecd.JourneyRepository
	ev              rexecd.ExecutionEventRepository
	ts              rexecd.TenantStatusReader
	metricsNotifier rexecd.TelemetryMetricsNotifier
}

// EndJourneyOption configures optional dependencies.
type EndJourneyOption func(*EndJourneyUseCase)

// WithEndJourneyTelemetryMetricsNotifier wires async GPS km finalization on journey_end.
func WithEndJourneyTelemetryMetricsNotifier(n rexecd.TelemetryMetricsNotifier) EndJourneyOption {
	return func(uc *EndJourneyUseCase) {
		uc.metricsNotifier = n
	}
}

// NewEndJourneyUseCase constructs the UC.
func NewEndJourneyUseCase(tx platdb.TxManager, jr rexecd.JourneyRepository, ev rexecd.ExecutionEventRepository, ts rexecd.TenantStatusReader, opts ...EndJourneyOption) *EndJourneyUseCase {
	uc := &EndJourneyUseCase{tx: tx, jr: jr, ev: ev, ts: ts}
	for _, o := range opts {
		o(uc)
	}
	return uc
}

// Execute persists journey_end plus closed row inside a DB transaction.
func (uc *EndJourneyUseCase) Execute(ctx context.Context, tenantID, driverID uuid.UUID, in EndJourneyInput) (*rexecd.DriverJourney, error) {
	if err := ensureTenantActive(ctx, tenantID, uc.ts); err != nil {
		return nil, err
	}
	clientEvt := uuid.New()
	if in.ClientEventID != nil {
		clientEvt = *in.ClientEventID
	}
	if existing, err := uc.ev.FindByClientEventID(ctx, tenantID, clientEvt); err != nil {
		return nil, err
	} else if existing != nil {
		if existing.EventType != rexecd.EventJourneyEnd || existing.JourneyID == nil {
			return nil, rexecd.ClientEventReuseConflictError()
		}
		return uc.jr.GetJourneyByID(ctx, tenantID, *existing.JourneyID)
	}

	active, err := uc.jr.GetActiveForDriver(ctx, tenantID, driverID)
	if err != nil {
		return nil, err
	}
	if active == nil {
		return nil, rexecd.ErrNoActiveJourneyForDriver()
	}
	busy, err := uc.jr.HasInProgressExecutions(ctx, tenantID, active.ID)
	if err != nil {
		return nil, err
	}
	if busy {
		return nil, rexecd.ErrJourneyBlockedByRunningExecution()
	}
	evRow := rexecd.ExecutionEvent{
		ID:               uuid.New(),
		TenantID:         tenantID,
		JourneyID:        &active.ID,
		EventType:        rexecd.EventJourneyEnd,
		ClientEventID:    clientEvt,
		DeviceOccurredAt: in.EndedAt,
	}
	var out *rexecd.DriverJourney
	err = uc.tx.WithTx(ctx, func(txCtx context.Context) error {
		if err := uc.ev.InsertEvent(txCtx, &evRow); err != nil {
			return err
		}
		closed, cerr := uc.jr.Close(txCtx, tenantID, active.ID, in.EndedAt, in.EndLat, in.EndLng)
		if cerr != nil {
			return cerr
		}
		out = closed
		return nil
	})
	if err != nil {
		return nil, err
	}
	if uc.metricsNotifier != nil && out != nil {
		uc.metricsNotifier.EnqueueJourneyEnded(ctx, tenantID, out.ID)
	}
	return out, nil
}
