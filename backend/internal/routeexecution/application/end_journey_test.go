package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	platdb "github.com/FlavioVilaca/tracking/internal/platform/database"
	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

type passthroughTx struct{}

func (passthroughTx) WithTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type endJrStub struct {
	active *rexecd.DriverJourney
	busy   bool
	closed *rexecd.DriverJourney
}

func (e *endJrStub) InsertJourney(context.Context, *rexecd.DriverJourney) error {
	panic("unimplemented")
}
func (e *endJrStub) GetJourneyByID(ctx context.Context, tenantID, journeyID uuid.UUID) (*rexecd.DriverJourney, error) {
	if e.closed != nil && e.closed.ID == journeyID {
		return e.closed, nil
	}
	panic("unimplemented")
}
func (e *endJrStub) GetActiveForDriver(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverJourney, error) {
	return e.active, nil
}
func (e *endJrStub) GetByDriverAndDate(context.Context, uuid.UUID, uuid.UUID, time.Time) (*rexecd.DriverJourney, error) {
	panic("unimplemented")
}
func (e *endJrStub) Close(context.Context, uuid.UUID, uuid.UUID, time.Time, *float64, *float64) (*rexecd.DriverJourney, error) {
	if e.closed == nil {
		now := time.Now().UTC()
		e.closed = &rexecd.DriverJourney{
			ID: e.active.ID, TenantID: e.active.TenantID, DriverID: e.active.DriverID,
			Status: rexecd.JourneyClosed, EndedAt: &now,
		}
	}
	return e.closed, nil
}
func (e *endJrStub) HasInProgressExecutions(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return e.busy, nil
}

type endEvStub struct {
	find *rexecd.ExecutionEvent
}

func (e *endEvStub) FindByClientEventID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.ExecutionEvent, error) {
	return e.find, nil
}
func (e *endEvStub) InsertEvent(context.Context, *rexecd.ExecutionEvent) error { return nil }
func (e *endEvStub) ListPassengerIDsBoardingResolvedForExecution(context.Context, uuid.UUID, uuid.UUID) ([]uuid.UUID, error) {
	return nil, nil
}

func TestEndJourney_blockedByRunningExec(t *testing.T) {
	t.Parallel()
	did := uuid.New()
	active := rexecd.DriverJourney{ID: uuid.New(), DriverID: did, Status: rexecd.JourneyActive}
	jr := &endJrStub{active: &active, busy: true}
	ev := &endEvStub{}
	uc := NewEndJourneyUseCase(passthroughTx{}, jr, ev, tenantStatusStub{status: "active"})
	_, err := uc.Execute(context.Background(), uuid.New(), did, EndJourneyInput{EndedAt: time.Now().UTC()})
	var coded *rexecd.CodedError
	require.ErrorAs(t, err, &coded)
	require.Equal(t, rexecd.ErrCodeNoActiveJourney, coded.Code)
}

func TestEndJourney_success(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	did := uuid.New()
	active := rexecd.DriverJourney{ID: uuid.New(), DriverID: did, TenantID: tid, Status: rexecd.JourneyActive}
	jr := &endJrStub{active: &active, busy: false}
	ev := &endEvStub{}
	uc := NewEndJourneyUseCase(passthroughTx{}, jr, ev, tenantStatusStub{status: "active"})
	out, err := uc.Execute(context.Background(), tid, did, EndJourneyInput{EndedAt: time.Now().UTC()})
	require.NoError(t, err)
	require.Equal(t, rexecd.JourneyClosed, out.Status)
}

var _ platdb.TxManager = passthroughTx{}
