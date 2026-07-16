package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	platdb "github.com/FlavioVilaca/tracking/internal/platform/database"
	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

// StartJourneyInput is the driver's day open payload.
type StartJourneyInput struct {
	OperationalDate time.Time
	StartedAt       time.Time
	StartLat        *float64
	StartLng        *float64
	ClientEventID   *uuid.UUID
}

// StartJourneyUseCase opens driver_journeys for today in the tenant TZ.
type StartJourneyUseCase struct {
	tx     platdb.TxManager
	jr     rexecd.JourneyRepository
	ev     rexecd.ExecutionEventRepository
	tzRead rexecd.TenantTimezoneReader
	ts     rexecd.TenantStatusReader
}

func NewStartJourneyUseCase(
	tx platdb.TxManager,
	jr rexecd.JourneyRepository,
	ev rexecd.ExecutionEventRepository,
	tz rexecd.TenantTimezoneReader,
	ts rexecd.TenantStatusReader,
) *StartJourneyUseCase {
	return &StartJourneyUseCase{tx: tx, jr: jr, ev: ev, tzRead: tz, ts: ts}
}

func (uc *StartJourneyUseCase) Execute(ctx context.Context, tenantID, driverID uuid.UUID, in StartJourneyInput) (*rexecd.DriverJourney, error) {
	if err := ensureTenantActive(ctx, tenantID, uc.ts); err != nil {
		return nil, err
	}
	tzName, err := uc.tzRead.GetTenantTimezone(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	expectedDay, err := operationalDateUTC(time.Now().UTC(), tzName)
	if err != nil {
		return nil, err
	}
	if !datesEqualUTC(in.OperationalDate, expectedDay) {
		return nil, rexecd.OperationalMismatchError("operational_date must match tenant-local calendar day")
	}

	clientEvt := uuid.New()
	if in.ClientEventID != nil {
		clientEvt = *in.ClientEventID
	}
	if existing, ferr := uc.ev.FindByClientEventID(ctx, tenantID, clientEvt); ferr != nil {
		return nil, ferr
	} else if existing != nil {
		switch existing.EventType {
		case rexecd.EventJourneyStart:
			if existing.JourneyID == nil {
				return nil, rexecd.ClientEventMalformedError()
			}
			return uc.jr.GetJourneyByID(ctx, tenantID, *existing.JourneyID)
		default:
			return nil, rexecd.ClientEventReuseConflictError()
		}
	}

	active, err := uc.jr.GetActiveForDriver(ctx, tenantID, driverID)
	if err != nil {
		return nil, err
	}
	if active != nil {
		return nil, rexecd.JourneyAlreadyActiveError()
	}

	prev, err := uc.jr.GetByDriverAndDate(ctx, tenantID, driverID, in.OperationalDate)
	if err != nil {
		return nil, err
	}
	if prev != nil && prev.Status == rexecd.JourneyClosed {
		return nil, rexecd.JourneyAlreadyClosedDayError()
	}
	if prev != nil && prev.Status == rexecd.JourneyActive {
		return nil, rexecd.JourneyAlreadyActiveError()
	}

	journeyID := uuid.New()
	out := rexecd.DriverJourney{
		ID:              journeyID,
		TenantID:        tenantID,
		DriverID:        driverID,
		OperationalDate: in.OperationalDate.UTC().Truncate(24 * time.Hour),
		Status:          rexecd.JourneyActive,
		StartedAt:       in.StartedAt,
		StartLat:        in.StartLat,
		StartLng:        in.StartLng,
	}
	eventRow := rexecd.ExecutionEvent{
		ID:               uuid.New(),
		TenantID:         tenantID,
		JourneyID:        &journeyID,
		EventType:        rexecd.EventJourneyStart,
		ClientEventID:    clientEvt,
		DeviceOccurredAt: in.StartedAt,
	}

	if err := uc.tx.WithTx(ctx, func(txCtx context.Context) error {
		if err := uc.jr.InsertJourney(txCtx, &out); err != nil {
			return err
		}
		return uc.ev.InsertEvent(txCtx, &eventRow)
	}); err != nil {
		return nil, err
	}
	return uc.jr.GetJourneyByID(ctx, tenantID, journeyID)
}
