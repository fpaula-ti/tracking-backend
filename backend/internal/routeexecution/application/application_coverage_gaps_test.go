package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

func TestStartJourney_operationalDateMismatch(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	drvID := uuid.New()
	ref := time.Now().UTC()
	wrongDay := ref.AddDate(0, 0, -2).UTC().Truncate(24 * time.Hour)
	jr := newSJJR()
	uc := NewStartJourneyUseCase(passthroughTx{}, jr, sjEvMem{}, sjTzStub{}, tenantStatusStub{status: "active"})
	_, err := uc.Execute(context.Background(), tid, drvID, StartJourneyInput{
		OperationalDate: wrongDay,
		StartedAt:       ref,
	})
	var coded *rexecd.CodedError
	require.ErrorAs(t, err, &coded)
	require.Equal(t, rexecd.ErrCodeOperationalDateMismatch, coded.Code)
}

func TestStartJourney_closedDayRejected(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	drvID := uuid.New()
	ref := time.Now().UTC()
	day, err := operationalDateUTC(ref, "America/Sao_Paulo")
	require.NoError(t, err)
	closedID := uuid.New()
	jr := newSJJR()
	jr.byID[closedID] = &rexecd.DriverJourney{
		ID: closedID, TenantID: tid, DriverID: drvID, OperationalDate: day, Status: rexecd.JourneyClosed,
	}
	byDate := &sjJrWithByDate{inner: jr, byDate: jr.byID[closedID]}
	uc := NewStartJourneyUseCase(passthroughTx{}, byDate, sjEvMem{}, sjTzStub{}, tenantStatusStub{status: "active"})
	_, err = uc.Execute(context.Background(), tid, drvID, StartJourneyInput{
		OperationalDate: day,
		StartedAt:       ref,
	})
	var coded *rexecd.CodedError
	require.ErrorAs(t, err, &coded)
	require.Equal(t, rexecd.ErrCodeJourneyAlreadyClosedDay, coded.Code)
}

func TestStartJourney_idempotentClientEvent(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	drvID := uuid.New()
	ref := time.Now().UTC()
	day, err := operationalDateUTC(ref, "America/Sao_Paulo")
	require.NoError(t, err)
	journeyID := uuid.New()
	clientEvt := uuid.New()
	jr := newSJJR()
	jr.byID[journeyID] = &rexecd.DriverJourney{ID: journeyID, TenantID: tid, DriverID: drvID, Status: rexecd.JourneyActive}
	ev := &sjEvWithFind{
		found: &rexecd.ExecutionEvent{
			EventType: rexecd.EventJourneyStart, JourneyID: &journeyID, ClientEventID: clientEvt,
		},
	}
	uc := NewStartJourneyUseCase(passthroughTx{}, jr, ev, sjTzStub{}, tenantStatusStub{status: "active"})
	out, err := uc.Execute(context.Background(), tid, drvID, StartJourneyInput{
		OperationalDate: day,
		StartedAt:       ref,
		ClientEventID:   &clientEvt,
	})
	require.NoError(t, err)
	require.Equal(t, journeyID, out.ID)
}

type sjJrWithByDate struct {
	inner  *sjJrMem
	byDate *rexecd.DriverJourney
}

func (s *sjJrWithByDate) InsertJourney(ctx context.Context, j *rexecd.DriverJourney) error {
	return s.inner.InsertJourney(ctx, j)
}
func (s *sjJrWithByDate) GetJourneyByID(ctx context.Context, tenantID, journeyID uuid.UUID) (*rexecd.DriverJourney, error) {
	return s.inner.GetJourneyByID(ctx, tenantID, journeyID)
}
func (s *sjJrWithByDate) GetActiveForDriver(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverJourney, error) {
	return nil, nil
}
func (s *sjJrWithByDate) GetByDriverAndDate(context.Context, uuid.UUID, uuid.UUID, time.Time) (*rexecd.DriverJourney, error) {
	return s.byDate, nil
}
func (s *sjJrWithByDate) Close(context.Context, uuid.UUID, uuid.UUID, time.Time, *float64, *float64) (*rexecd.DriverJourney, error) {
	panic("ni")
}
func (s *sjJrWithByDate) HasInProgressExecutions(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	panic("ni")
}

type sjEvWithFind struct {
	found *rexecd.ExecutionEvent
}

func (e *sjEvWithFind) FindByClientEventID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.ExecutionEvent, error) {
	return e.found, nil
}
func (sjEvWithFind) InsertEvent(context.Context, *rexecd.ExecutionEvent) error { return nil }
func (sjEvWithFind) ListPassengerIDsBoardingResolvedForExecution(context.Context, uuid.UUID, uuid.UUID) ([]uuid.UUID, error) {
	return nil, nil
}

func TestGetRouteExecutionDriver_success(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	uid := uuid.New()
	did := uuid.New()
	exID := uuid.New()
	ex := rexecd.RouteExecution{ID: exID, EffectiveDriverID: did}
	stub := &queryExecRepoStub{byID: &ex}
	out, err := NewGetRouteExecutionDriverUseCase(stub, drvStub{brief: &rexecd.DriverBrief{ID: did, Status: "active"}}).
		Execute(context.Background(), tid, uid, exID)
	require.NoError(t, err)
	require.Equal(t, exID, out.ID)
}

func TestGetRouteExecutionDriver_jwtNotLinked(t *testing.T) {
	t.Parallel()
	_, err := NewGetRouteExecutionDriverUseCase(&queryExecRepoStub{}, drvStub{brief: nil}).
		Execute(context.Background(), uuid.New(), uuid.New(), uuid.New())
	var coded *rexecd.CodedError
	require.ErrorAs(t, err, &coded)
	require.Equal(t, rexecd.ErrCodeDriverNotFound, coded.Code)
}

func TestPatchRouteExecution_rejectsCancelAndAssignTogether(t *testing.T) {
	t.Parallel()
	cancel := rexecd.ExecCancelled
	assign := uuid.New()
	uc := NewPatchRouteExecutionUseCase(&patchExecRepoStub{byID: &rexecd.RouteExecution{}}, patchDriverRepoStub{})
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), PatchRouteExecutionInput{
		Status: &cancel, EffectiveDriverID: &assign,
	})
	var coded *rexecd.CodedError
	require.ErrorAs(t, err, &coded)
	require.Equal(t, rexecd.ErrCodeInvalidStateTransition, coded.Code)
}

func TestPatchRouteExecution_inactiveDriverOnAssign(t *testing.T) {
	t.Parallel()
	exID := uuid.New()
	assign := uuid.New()
	org := rexecd.RouteExecution{ID: exID, Status: rexecd.ExecInterruptedContingency}
	st := rexecd.ExecAwaitingDriver
	uc := NewPatchRouteExecutionUseCase(
		&patchExecRepoStub{byID: &org},
		patchDriverRepoStub{brief: &rexecd.DriverBrief{ID: assign, Status: "inactive"}},
	)
	_, err := uc.Execute(context.Background(), uuid.New(), exID, PatchRouteExecutionInput{
		EffectiveDriverID: &assign, Status: &st,
	})
	var coded *rexecd.CodedError
	require.ErrorAs(t, err, &coded)
	require.Equal(t, rexecd.ErrCodeDriverInactive, coded.Code)
}

func TestPatchRouteExecution_notFound(t *testing.T) {
	t.Parallel()
	uc := NewPatchRouteExecutionUseCase(&patchExecRepoStub{byID: nil}, patchDriverRepoStub{})
	cancel := rexecd.ExecCancelled
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), PatchRouteExecutionInput{Status: &cancel})
	var coded *rexecd.CodedError
	require.ErrorAs(t, err, &coded)
	require.Equal(t, rexecd.ErrCodeRouteExecutionNotFound, coded.Code)
}

func TestPatchRouteExecution_noopReturnsSameRow(t *testing.T) {
	t.Parallel()
	exID := uuid.New()
	org := rexecd.RouteExecution{ID: exID, Status: rexecd.ExecPlanned}
	uc := NewPatchRouteExecutionUseCase(&patchExecRepoStub{byID: &org}, patchDriverRepoStub{})
	out, err := uc.Execute(context.Background(), uuid.New(), exID, PatchRouteExecutionInput{})
	require.NoError(t, err)
	require.Equal(t, exID, out.ID)
}

func TestAssumeRouteExecution_noActiveJourney(t *testing.T) {
	t.Parallel()
	uc := NewAssumeRouteExecutionUseCase(
		passthroughTx{},
		&assumeJrStub{j: nil},
		&assumeXrCalls{origin: &rexecd.RouteExecution{Status: rexecd.ExecInterruptedContingency}},
		drvStub{brief: &rexecd.DriverBrief{ID: uuid.New(), Status: "active"}},
		vehStub{v: &rexecd.VehicleBrief{ID: uuid.New(), Status: "active"}},
		tenantStatusStub{status: "active"},
	)
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), uuid.New(), AssumeRouteExecutionInput{})
	var coded *rexecd.CodedError
	require.ErrorAs(t, err, &coded)
	require.Equal(t, rexecd.ErrCodeNoActiveJourney, coded.Code)
}

func TestAssumeRouteExecution_wrongOriginStatus(t *testing.T) {
	t.Parallel()
	opDay := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	activeJ := rexecd.DriverJourney{ID: uuid.New(), OperationalDate: opDay}
	origin := rexecd.RouteExecution{ID: uuid.New(), Status: rexecd.ExecPlanned, OperationalDate: opDay}
	uc := NewAssumeRouteExecutionUseCase(
		passthroughTx{},
		&assumeJrStub{j: &activeJ},
		&assumeXrCalls{origin: &origin},
		drvStub{brief: &rexecd.DriverBrief{ID: uuid.New(), Status: "active"}},
		vehStub{v: &rexecd.VehicleBrief{ID: uuid.New(), Status: "active"}},
		tenantStatusStub{status: "active"},
	)
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), origin.ID, AssumeRouteExecutionInput{})
	var coded *rexecd.CodedError
	require.ErrorAs(t, err, &coded)
	require.Equal(t, rexecd.ErrCodeInvalidStateTransition, coded.Code)
}

func TestEndJourney_noActiveJourney(t *testing.T) {
	t.Parallel()
	jr := &endJrStub{active: nil}
	uc := NewEndJourneyUseCase(passthroughTx{}, jr, &endEvStub{}, tenantStatusStub{status: "active"})
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), EndJourneyInput{EndedAt: time.Now().UTC()})
	var coded *rexecd.CodedError
	require.ErrorAs(t, err, &coded)
	require.Equal(t, rexecd.ErrCodeNoActiveJourney, coded.Code)
}

func TestEndJourney_idempotentClientEvent(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	did := uuid.New()
	journeyID := uuid.New()
	clientEvt := uuid.New()
	closed := rexecd.DriverJourney{ID: journeyID, TenantID: tid, DriverID: did, Status: rexecd.JourneyClosed}
	jr := &endJrStub{active: &rexecd.DriverJourney{ID: journeyID, DriverID: did, Status: rexecd.JourneyActive}, closed: &closed}
	ev := &endEvStub{
		find: &rexecd.ExecutionEvent{EventType: rexecd.EventJourneyEnd, JourneyID: &journeyID, ClientEventID: clientEvt},
	}
	uc := NewEndJourneyUseCase(passthroughTx{}, jr, ev, tenantStatusStub{status: "active"})
	out, err := uc.Execute(context.Background(), tid, did, EndJourneyInput{EndedAt: time.Now().UTC(), ClientEventID: &clientEvt})
	require.NoError(t, err)
	require.Equal(t, rexecd.JourneyClosed, out.Status)
}

func TestGetDriverRouteOperationalView_routeMissing(t *testing.T) {
	t.Parallel()
	ex := &rexecd.RouteExecution{ID: uuid.New(), RouteID: uuid.New(), EffectiveDriverID: uuid.New()}
	uc := NewGetDriverRouteOperationalViewUseCase(
		opViewExecGetter{ex: ex},
		opViewRouteRepo{rt: nil},
		opViewPickupRepo{},
		opViewPassengerRepo{},
		opViewEventRepo{},
	)
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), ex.ID)
	var coded *rexecd.CodedError
	require.ErrorAs(t, err, &coded)
	require.Equal(t, rexecd.ErrCodeRouteExecutionNotFound, coded.Code)
}

func TestCreateRouteExecution_noActiveJourney(t *testing.T) {
	t.Parallel()
	uc := NewCreateRouteExecutionUseCase(
		&createJrStub{j: nil},
		&createXrStub{},
		drvStub{brief: &rexecd.DriverBrief{ID: uuid.New(), Status: "active"}},
		vehStub{v: &rexecd.VehicleBrief{ID: uuid.New(), Status: "active"}},
		gateOK{},
		tenantStatusStub{status: "active"},
	)
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), CreateRouteExecutionInput{
		RouteID: uuid.New(), Direction: rexecd.DirectionOutbound, EffectiveVehicleID: uuid.New(),
	})
	var coded *rexecd.CodedError
	require.ErrorAs(t, err, &coded)
	require.Equal(t, rexecd.ErrCodeNoActiveJourney, coded.Code)
}
