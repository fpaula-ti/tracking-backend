package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

type postXrStub struct {
	ex *rexecd.RouteExecution
}

func (p *postXrStub) InsertExecution(context.Context, *rexecd.RouteExecution) error { panic("ni") }
func (p *postXrStub) GetByID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	return p.ex, nil
}
func (p *postXrStub) PatchExecution(context.Context, uuid.UUID, uuid.UUID, rexecd.RouteExecutionUpdate) (*rexecd.RouteExecution, error) {
	panic("ni")
}
func (p *postXrStub) UpdateAssignment(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, rexecd.RouteExecutionStatus) (*rexecd.RouteExecution, error) {
	panic("ni")
}
func (p *postXrStub) ListForDriverOperationalDate(context.Context, uuid.UUID, uuid.UUID, time.Time) ([]rexecd.RouteExecution, error) {
	panic("ni")
}
func (*postXrStub) ListOpenInterruptedContingencyForOperationalDate(context.Context, uuid.UUID, time.Time) ([]rexecd.RouteExecution, error) {
	panic("ni")
}
func (p *postXrStub) ListAdmin(context.Context, rexecd.ExecutionListFilter) ([]rexecd.RouteExecution, int, error) {
	panic("ni")
}
func (p *postXrStub) HasContinuationInFlight(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	panic("ni")
}
func (p *postXrStub) GetInProgressForJourney(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	panic("ni")
}
func (p *postXrStub) GetLatestForJourney(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	panic("ni")
}

type postEvStub struct{}

func (postEvStub) FindByClientEventID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.ExecutionEvent, error) {
	return nil, nil
}
func (postEvStub) InsertEvent(context.Context, *rexecd.ExecutionEvent) error { return nil }
func (postEvStub) ListPassengerIDsBoardingResolvedForExecution(context.Context, uuid.UUID, uuid.UUID) ([]uuid.UUID, error) {
	return nil, nil
}

type postJrStub struct {
	j *rexecd.DriverJourney
}

func (p *postJrStub) InsertJourney(context.Context, *rexecd.DriverJourney) error { panic("ni") }
func (p *postJrStub) GetJourneyByID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverJourney, error) {
	panic("ni")
}
func (p *postJrStub) GetActiveForDriver(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverJourney, error) {
	return p.j, nil
}
func (p *postJrStub) GetByDriverAndDate(context.Context, uuid.UUID, uuid.UUID, time.Time) (*rexecd.DriverJourney, error) {
	panic("ni")
}
func (p *postJrStub) Close(context.Context, uuid.UUID, uuid.UUID, time.Time, *float64, *float64) (*rexecd.DriverJourney, error) {
	panic("ni")
}
func (p *postJrStub) HasInProgressExecutions(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	panic("ni")
}

func TestPostExecutionEvent_unknownType(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	uid := uuid.New()
	drvID := uuid.New()
	exID := uuid.New()
	jid := uuid.New()
	ex := rexecd.RouteExecution{
		ID: exID, TenantID: tid, JourneyID: jid,
		EffectiveDriverID: drvID,
		Status:            rexecd.ExecPlanned,
		CreatedAt:         time.Now().UTC(),
	}
	uc := NewPostExecutionEventUseCase(
		passthroughTx{},
		&postJrStub{j: &rexecd.DriverJourney{ID: jid, TenantID: tid}},
		&postXrStub{ex: &ex},
		postEvStub{},
		drvStub{brief: &rexecd.DriverBrief{ID: drvID, Status: "active"}},
		tenantStatusStub{status: "active"},
		nil, nil, nil,
	)
	_, _, _, err := uc.Execute(context.Background(), tid, uid, exID, PostExecutionEventInput{
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: time.Now().UTC(),
		EventType:        rexecd.ExecutionEventType("unknown_kind"),
	})
	require.Error(t, err)
}

// xrMut implements RouteExecutionRepository for PostExecutionEvent tests (mutable execution row).
type xrMut struct {
	ex *rexecd.RouteExecution
}

func (x *xrMut) InsertExecution(context.Context, *rexecd.RouteExecution) error { panic("ni") }

func (x *xrMut) GetByID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	cp := *x.ex
	return &cp, nil
}

func (x *xrMut) PatchExecution(_ context.Context, _ uuid.UUID, id uuid.UUID, u rexecd.RouteExecutionUpdate) (*rexecd.RouteExecution, error) {
	if id != x.ex.ID {
		panic("unexpected execution id")
	}
	x.ex.Status = u.Status
	if u.SetStartedAt {
		x.ex.StartedAt = u.StartedAt
	}
	if u.SetEndedAt {
		x.ex.EndedAt = u.EndedAt
	}
	if u.SetRoutePublishedVersion {
		x.ex.RoutePublishedVersion = u.RoutePublishedVersion
	}
	cp := *x.ex
	return &cp, nil
}

func (x *xrMut) UpdateAssignment(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, rexecd.RouteExecutionStatus) (*rexecd.RouteExecution, error) {
	panic("ni")
}

func (x *xrMut) ListForDriverOperationalDate(context.Context, uuid.UUID, uuid.UUID, time.Time) ([]rexecd.RouteExecution, error) {
	panic("ni")
}

func (*xrMut) ListOpenInterruptedContingencyForOperationalDate(context.Context, uuid.UUID, time.Time) ([]rexecd.RouteExecution, error) {
	panic("ni")
}

func (x *xrMut) ListAdmin(context.Context, rexecd.ExecutionListFilter) ([]rexecd.RouteExecution, int, error) {
	panic("ni")
}

func (x *xrMut) HasContinuationInFlight(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	panic("ni")
}
func (x *xrMut) GetInProgressForJourney(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	if x.ex != nil && x.ex.Status == rexecd.ExecInProgress {
		cp := *x.ex
		return &cp, nil
	}
	return nil, nil
}
func (x *xrMut) GetLatestForJourney(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	if x.ex == nil {
		return nil, nil
	}
	cp := *x.ex
	return &cp, nil
}

type evMem struct {
	prev       *rexecd.ExecutionEvent
	insertErr  error
	insertions int
}

func (e *evMem) FindByClientEventID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.ExecutionEvent, error) {
	return e.prev, nil
}

func (e *evMem) InsertEvent(context.Context, *rexecd.ExecutionEvent) error {
	if e.insertErr != nil {
		return e.insertErr
	}
	e.insertions++
	return nil
}

func (e *evMem) ListPassengerIDsBoardingResolvedForExecution(context.Context, uuid.UUID, uuid.UUID) ([]uuid.UUID, error) {
	return nil, nil
}

type pubVerStub struct {
	v   int
	err error
}

func (p pubVerStub) GetPublishedVersion(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return p.v, p.err
}

type ppStub struct {
	passengerRoute uuid.UUID
	passengerErr   error
	pickupOK       bool
	pickupErr      error
}

func (p ppStub) GetPassengerRouteID(context.Context, uuid.UUID, uuid.UUID) (uuid.UUID, error) {
	return p.passengerRoute, p.passengerErr
}

func (p ppStub) PickupBelongsToRoute(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (bool, error) {
	return p.pickupOK, p.pickupErr
}

func baseExec(tid, jid, rid, drvID uuid.UUID, st rexecd.RouteExecutionStatus) *rexecd.RouteExecution {
	now := time.Now().UTC()
	op := time.Date(2026, 8, 20, 0, 0, 0, 0, time.UTC)
	v := 2
	return &rexecd.RouteExecution{
		ID:                    uuid.New(),
		TenantID:              tid,
		JourneyID:             jid,
		RouteID:               rid,
		OperationalDate:       op,
		Direction:             rexecd.DirectionOutbound,
		EffectiveVehicleID:    uuid.New(),
		EffectiveDriverID:     drvID,
		Status:                st,
		RoutePublishedVersion: &v,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
}

func TestPostExecutionEvent_tenantSuspended(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	ex := baseExec(tid, uuid.New(), uuid.New(), uuid.New(), rexecd.ExecPlanned)
	uc := NewPostExecutionEventUseCase(
		passthroughTx{},
		&postJrStub{j: &rexecd.DriverJourney{ID: ex.JourneyID}},
		&xrMut{ex: ex},
		&evMem{},
		drvStub{brief: &rexecd.DriverBrief{ID: ex.EffectiveDriverID, Status: "active"}},
		tenantStatusStub{status: "suspended"},
		pubVerStub{v: 2}, ppStub{}, gateOK{},
	)
	_, _, _, err := uc.Execute(context.Background(), tid, uuid.New(), ex.ID, PostExecutionEventInput{
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: time.Now().UTC(),
		EventType:        rexecd.EventNote,
	})
	require.Error(t, err)
}

func TestPostExecutionEvent_driverNilBrief(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	ex := baseExec(tid, uuid.New(), uuid.New(), uuid.New(), rexecd.ExecInProgress)
	uc := NewPostExecutionEventUseCase(
		passthroughTx{},
		&postJrStub{j: &rexecd.DriverJourney{ID: ex.JourneyID}},
		&xrMut{ex: ex},
		&evMem{},
		drvStub{brief: nil},
		tenantStatusStub{status: "active"},
		pubVerStub{v: 2}, ppStub{}, gateOK{},
	)
	_, _, _, err := uc.Execute(context.Background(), tid, uuid.New(), ex.ID, PostExecutionEventInput{
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: time.Now().UTC(),
		EventType:        rexecd.EventNote,
	})
	require.Error(t, err)
}

func TestPostExecutionEvent_idempotentReplay(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	uid := uuid.New()
	cid := uuid.New()
	ex := baseExec(tid, uuid.New(), uuid.New(), uuid.New(), rexecd.ExecPlanned)
	prev := &rexecd.ExecutionEvent{
		ID:               uuid.New(),
		TenantID:         tid,
		RouteExecutionID: &ex.ID,
		EventType:        rexecd.EventNote,
		ClientEventID:    cid,
		DeviceOccurredAt: time.Now().UTC(),
	}
	uc := NewPostExecutionEventUseCase(
		passthroughTx{},
		&postJrStub{j: &rexecd.DriverJourney{ID: ex.JourneyID}},
		&xrMut{ex: ex},
		&evMem{prev: prev},
		drvStub{brief: &rexecd.DriverBrief{ID: ex.EffectiveDriverID, Status: "active"}},
		tenantStatusStub{status: "active"},
		pubVerStub{v: 2}, ppStub{}, gateOK{},
	)
	got, created, _, err := uc.Execute(context.Background(), tid, uid, ex.ID, PostExecutionEventInput{
		ClientEventID:    cid,
		DeviceOccurredAt: time.Now().UTC(),
		EventType:        rexecd.EventNote,
	})
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, prev.ID, got.ID)
}

func TestPostExecutionEvent_idempotent_conflictDifferentExec(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	uid := uuid.New()
	cid := uuid.New()
	ex := baseExec(tid, uuid.New(), uuid.New(), uuid.New(), rexecd.ExecPlanned)
	other := uuid.New()
	prev := &rexecd.ExecutionEvent{
		ID:               uuid.New(),
		TenantID:         tid,
		RouteExecutionID: &other,
		EventType:        rexecd.EventNote,
		ClientEventID:    cid,
		DeviceOccurredAt: time.Now().UTC(),
	}
	uc := NewPostExecutionEventUseCase(
		passthroughTx{},
		&postJrStub{j: &rexecd.DriverJourney{ID: ex.JourneyID}},
		&xrMut{ex: ex},
		&evMem{prev: prev},
		drvStub{brief: &rexecd.DriverBrief{ID: ex.EffectiveDriverID, Status: "active"}},
		tenantStatusStub{status: "active"},
		pubVerStub{v: 2}, ppStub{}, gateOK{},
	)
	_, _, _, err := uc.Execute(context.Background(), tid, uid, ex.ID, PostExecutionEventInput{
		ClientEventID:    cid,
		DeviceOccurredAt: time.Now().UTC(),
		EventType:        rexecd.EventNote,
	})
	require.Error(t, err)
}

func TestPostExecutionEvent_routeStart_moves_to_in_progress(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	uid := uuid.New()
	ex := baseExec(tid, uuid.New(), uuid.New(), uuid.New(), rexecd.ExecPlanned)
	xr := &xrMut{ex: ex}
	ev := &evMem{}
	uc := NewPostExecutionEventUseCase(
		passthroughTx{},
		&postJrStub{j: &rexecd.DriverJourney{ID: ex.JourneyID}},
		xr,
		ev,
		drvStub{brief: &rexecd.DriverBrief{ID: ex.EffectiveDriverID, Status: "active"}},
		tenantStatusStub{status: "active"},
		pubVerStub{v: 5}, ppStub{}, gateOK{},
	)
	at := time.Now().UTC()
	_, created, patched, err := uc.Execute(context.Background(), tid, uid, ex.ID, PostExecutionEventInput{
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: at,
		EventType:        rexecd.EventRouteStart,
	})
	require.NoError(t, err)
	require.True(t, created)
	require.NotNil(t, patched)
	require.Equal(t, rexecd.ExecInProgress, patched.Status)
	require.Equal(t, 1, ev.insertions)
}

func TestPostExecutionEvent_RN175_routeStart_requiresActiveJourneyMatchingExecution(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	uid := uuid.New()
	ex := baseExec(tid, uuid.New(), uuid.New(), uuid.New(), rexecd.ExecPlanned)
	ucNoJ := NewPostExecutionEventUseCase(
		passthroughTx{},
		&postJrStub{j: nil},
		&xrMut{ex: ex},
		&evMem{},
		drvStub{brief: &rexecd.DriverBrief{ID: ex.EffectiveDriverID, Status: "active"}},
		tenantStatusStub{status: "active"},
		pubVerStub{v: 2}, ppStub{}, gateOK{},
	)
	_, _, _, err := ucNoJ.Execute(context.Background(), tid, uid, ex.ID, PostExecutionEventInput{
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: time.Now().UTC(),
		EventType:        rexecd.EventRouteStart,
	})
	var coded *rexecd.CodedError
	require.ErrorAs(t, err, &coded)
	require.Equal(t, rexecd.ErrCodeJourneyRequiredBeforeRouteStart, coded.Code)

	otherJourney := uuid.New()
	ucMismatch := NewPostExecutionEventUseCase(
		passthroughTx{},
		&postJrStub{j: &rexecd.DriverJourney{ID: otherJourney}},
		&xrMut{ex: ex},
		&evMem{},
		drvStub{brief: &rexecd.DriverBrief{ID: ex.EffectiveDriverID, Status: "active"}},
		tenantStatusStub{status: "active"},
		pubVerStub{v: 2}, ppStub{}, gateOK{},
	)
	_, _, _, err = ucMismatch.Execute(context.Background(), tid, uid, ex.ID, PostExecutionEventInput{
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: time.Now().UTC(),
		EventType:        rexecd.EventRouteStart,
	})
	require.ErrorAs(t, err, &coded)
	require.Equal(t, rexecd.ErrCodeJourneyRequiredBeforeRouteStart, coded.Code)
}

func TestPostExecutionEvent_RN175_nonRouteStart_stillUsesNoActiveJourneyWhenEnvelopeMissing(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	uid := uuid.New()
	ex := baseExec(tid, uuid.New(), uuid.New(), uuid.New(), rexecd.ExecInProgress)
	uc := NewPostExecutionEventUseCase(
		passthroughTx{},
		&postJrStub{j: nil},
		&xrMut{ex: ex},
		&evMem{},
		drvStub{brief: &rexecd.DriverBrief{ID: ex.EffectiveDriverID, Status: "active"}},
		tenantStatusStub{status: "active"},
		pubVerStub{v: 2}, ppStub{}, gateOK{},
	)
	_, _, _, err := uc.Execute(context.Background(), tid, uid, ex.ID, PostExecutionEventInput{
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: time.Now().UTC(),
		EventType:        rexecd.EventNote,
	})
	var coded *rexecd.CodedError
	require.ErrorAs(t, err, &coded)
	require.Equal(t, rexecd.ErrCodeNoActiveJourney, coded.Code)
}

func TestPostExecutionEvent_note_requires_in_progress(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	ex := baseExec(tid, uuid.New(), uuid.New(), uuid.New(), rexecd.ExecPlanned)
	uc := NewPostExecutionEventUseCase(
		passthroughTx{},
		&postJrStub{j: &rexecd.DriverJourney{ID: ex.JourneyID}},
		&xrMut{ex: ex},
		&evMem{},
		drvStub{brief: &rexecd.DriverBrief{ID: ex.EffectiveDriverID, Status: "active"}},
		tenantStatusStub{status: "active"},
		pubVerStub{v: 2}, ppStub{}, gateOK{},
	)
	_, _, _, err := uc.Execute(context.Background(), tid, uuid.New(), ex.ID, PostExecutionEventInput{
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: time.Now().UTC(),
		EventType:        rexecd.EventNote,
	})
	require.Error(t, err)
}

func TestPostExecutionEvent_routeEnd_after_start(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	uid := uuid.New()
	ex := baseExec(tid, uuid.New(), uuid.New(), uuid.New(), rexecd.ExecPlanned)
	xr := &xrMut{ex: ex}
	ev := &evMem{}
	uc := NewPostExecutionEventUseCase(
		passthroughTx{},
		&postJrStub{j: &rexecd.DriverJourney{ID: ex.JourneyID}},
		xr,
		ev,
		drvStub{brief: &rexecd.DriverBrief{ID: ex.EffectiveDriverID, Status: "active"}},
		tenantStatusStub{status: "active"},
		pubVerStub{v: 3}, ppStub{}, gateOK{},
	)
	at := time.Now().UTC()
	_, _, _, err := uc.Execute(context.Background(), tid, uid, ex.ID, PostExecutionEventInput{
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: at,
		EventType:        rexecd.EventRouteStart,
	})
	require.NoError(t, err)

	_, _, patched, err := uc.Execute(context.Background(), tid, uid, ex.ID, PostExecutionEventInput{
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: at.Add(time.Minute),
		EventType:        rexecd.EventRouteEnd,
	})
	require.NoError(t, err)
	require.NotNil(t, patched)
	require.Equal(t, rexecd.ExecCompleted, patched.Status)
}

func TestPostExecutionEvent_vehicleBreakdown_after_start(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	uid := uuid.New()
	ex := baseExec(tid, uuid.New(), uuid.New(), uuid.New(), rexecd.ExecPlanned)
	xr := &xrMut{ex: ex}
	ev := &evMem{}
	uc := NewPostExecutionEventUseCase(
		passthroughTx{},
		&postJrStub{j: &rexecd.DriverJourney{ID: ex.JourneyID}},
		xr,
		ev,
		drvStub{brief: &rexecd.DriverBrief{ID: ex.EffectiveDriverID, Status: "active"}},
		tenantStatusStub{status: "active"},
		pubVerStub{v: 3}, ppStub{}, gateOK{},
	)
	at := time.Now().UTC()
	_, _, _, err := uc.Execute(context.Background(), tid, uid, ex.ID, PostExecutionEventInput{
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: at,
		EventType:        rexecd.EventRouteStart,
	})
	require.NoError(t, err)

	_, _, patched, err := uc.Execute(context.Background(), tid, uid, ex.ID, PostExecutionEventInput{
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: at.Add(time.Minute),
		EventType:        rexecd.EventVehicleBreakdown,
	})
	require.NoError(t, err)
	require.NotNil(t, patched)
	require.Equal(t, rexecd.ExecInterruptedContingency, patched.Status)
}

func TestPostExecutionEvent_routeStart_uses_pub_when_no_published_version_on_row(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	uid := uuid.New()
	ex := baseExec(tid, uuid.New(), uuid.New(), uuid.New(), rexecd.ExecPlanned)
	ex.RoutePublishedVersion = nil
	xr := &xrMut{ex: ex}
	ev := &evMem{}
	uc := NewPostExecutionEventUseCase(
		passthroughTx{},
		&postJrStub{j: &rexecd.DriverJourney{ID: ex.JourneyID}},
		xr,
		ev,
		drvStub{brief: &rexecd.DriverBrief{ID: ex.EffectiveDriverID, Status: "active"}},
		tenantStatusStub{status: "active"},
		pubVerStub{v: 9}, ppStub{}, gateOK{},
	)
	_, created, patched, err := uc.Execute(context.Background(), tid, uid, ex.ID, PostExecutionEventInput{
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: time.Now().UTC(),
		EventType:        rexecd.EventRouteStart,
	})
	require.NoError(t, err)
	require.True(t, created)
	require.NotNil(t, patched)
	require.NotNil(t, patched.RoutePublishedVersion)
	require.Equal(t, 9, *patched.RoutePublishedVersion)
}

func TestPostExecutionEvent_routeStart_gate_failure(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	uid := uuid.New()
	ex := baseExec(tid, uuid.New(), uuid.New(), uuid.New(), rexecd.ExecPlanned)
	ex.RoutePublishedVersion = nil
	uc := NewPostExecutionEventUseCase(
		passthroughTx{},
		&postJrStub{j: &rexecd.DriverJourney{ID: ex.JourneyID}},
		&xrMut{ex: ex},
		&evMem{},
		drvStub{brief: &rexecd.DriverBrief{ID: ex.EffectiveDriverID, Status: "active"}},
		tenantStatusStub{status: "active"},
		pubVerStub{v: 4}, ppStub{}, gateErr{},
	)
	_, _, _, err := uc.Execute(context.Background(), tid, uid, ex.ID, PostExecutionEventInput{
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: time.Now().UTC(),
		EventType:        rexecd.EventRouteStart,
	})
	require.Error(t, err)
}

func TestPostExecutionEvent_passenger_validation_and_success(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	uid := uuid.New()
	passengerID := uuid.New()
	pickupID := uuid.New()
	ex := baseExec(tid, uuid.New(), uuid.New(), uuid.New(), rexecd.ExecInProgress)

	ucMissing := NewPostExecutionEventUseCase(
		passthroughTx{},
		&postJrStub{j: &rexecd.DriverJourney{ID: ex.JourneyID}},
		&xrMut{ex: copyExec(ex)},
		&evMem{},
		drvStub{brief: &rexecd.DriverBrief{ID: ex.EffectiveDriverID, Status: "active"}},
		tenantStatusStub{status: "active"},
		pubVerStub{v: 2}, ppStub{passengerRoute: ex.RouteID}, gateOK{},
	)
	_, _, _, err := ucMissing.Execute(context.Background(), tid, uid, ex.ID, PostExecutionEventInput{
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: time.Now().UTC(),
		EventType:        rexecd.EventPassengerBoarded,
	})
	require.Error(t, err)

	ucWrongRoute := NewPostExecutionEventUseCase(
		passthroughTx{},
		&postJrStub{j: &rexecd.DriverJourney{ID: ex.JourneyID}},
		&xrMut{ex: copyExec(ex)},
		&evMem{},
		drvStub{brief: &rexecd.DriverBrief{ID: ex.EffectiveDriverID, Status: "active"}},
		tenantStatusStub{status: "active"},
		pubVerStub{v: 2}, ppStub{passengerRoute: uuid.New()}, gateOK{},
	)
	_, _, _, err = ucWrongRoute.Execute(context.Background(), tid, uid, ex.ID, PostExecutionEventInput{
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: time.Now().UTC(),
		EventType:        rexecd.EventPassengerBoarded,
		PassengerID:      &passengerID,
	})
	require.Error(t, err)

	ucBadPickup := NewPostExecutionEventUseCase(
		passthroughTx{},
		&postJrStub{j: &rexecd.DriverJourney{ID: ex.JourneyID}},
		&xrMut{ex: copyExec(ex)},
		&evMem{},
		drvStub{brief: &rexecd.DriverBrief{ID: ex.EffectiveDriverID, Status: "active"}},
		tenantStatusStub{status: "active"},
		pubVerStub{v: 2}, ppStub{passengerRoute: ex.RouteID, pickupOK: false}, gateOK{},
	)
	_, _, _, err = ucBadPickup.Execute(context.Background(), tid, uid, ex.ID, PostExecutionEventInput{
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: time.Now().UTC(),
		EventType:        rexecd.EventPassengerAbsent,
		PassengerID:      &passengerID,
		PickupPointID:    &pickupID,
	})
	require.Error(t, err)

	evOK := &evMem{}
	exCopy := copyExec(ex)
	ucOK := NewPostExecutionEventUseCase(
		passthroughTx{},
		&postJrStub{j: &rexecd.DriverJourney{ID: exCopy.JourneyID}},
		&xrMut{ex: exCopy},
		evOK,
		drvStub{brief: &rexecd.DriverBrief{ID: exCopy.EffectiveDriverID, Status: "active"}},
		tenantStatusStub{status: "active"},
		pubVerStub{v: 2}, ppStub{passengerRoute: exCopy.RouteID, pickupOK: true}, gateOK{},
	)
	_, created, _, err := ucOK.Execute(context.Background(), tid, uid, exCopy.ID, PostExecutionEventInput{
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: time.Now().UTC(),
		EventType:        rexecd.EventPassengerBoarded,
		PassengerID:      &passengerID,
		PickupPointID:    &pickupID,
	})
	require.NoError(t, err)
	require.True(t, created)
	require.Equal(t, 1, evOK.insertions)
}

func copyExec(src *rexecd.RouteExecution) *rexecd.RouteExecution {
	cp := *src
	return &cp
}
