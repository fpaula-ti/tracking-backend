package infrastructure

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
	tdomain "github.com/FlavioVilaca/tracking/internal/telemetry/domain"
)

type journeyRepoStub struct {
	active    *rexecd.DriverJourney
	activeErr error
}

func (journeyRepoStub) InsertJourney(context.Context, *rexecd.DriverJourney) error {
	return errors.New("not implemented")
}
func (journeyRepoStub) GetJourneyByID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverJourney, error) {
	return nil, errors.New("not implemented")
}
func (s journeyRepoStub) GetActiveForDriver(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverJourney, error) {
	return s.active, s.activeErr
}
func (journeyRepoStub) GetByDriverAndDate(context.Context, uuid.UUID, uuid.UUID, time.Time) (*rexecd.DriverJourney, error) {
	return nil, errors.New("not implemented")
}
func (journeyRepoStub) Close(context.Context, uuid.UUID, uuid.UUID, time.Time, *float64, *float64) (*rexecd.DriverJourney, error) {
	return nil, errors.New("not implemented")
}
func (journeyRepoStub) HasInProgressExecutions(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return false, errors.New("not implemented")
}

type routeExecRepoStub struct {
	inProg    *rexecd.RouteExecution
	inProgErr error
	byID      *rexecd.RouteExecution
	byIDErr   error
	latest    *rexecd.RouteExecution
	latestErr error
}

func (routeExecRepoStub) InsertExecution(context.Context, *rexecd.RouteExecution) error {
	return errors.New("not implemented")
}
func (s routeExecRepoStub) GetByID(_ context.Context, _ uuid.UUID, id uuid.UUID) (*rexecd.RouteExecution, error) {
	if s.byID != nil && s.byID.ID == id {
		return s.byID, s.byIDErr
	}
	return nil, s.byIDErr
}
func (routeExecRepoStub) PatchExecution(context.Context, uuid.UUID, uuid.UUID, rexecd.RouteExecutionUpdate) (*rexecd.RouteExecution, error) {
	return nil, errors.New("not implemented")
}
func (routeExecRepoStub) UpdateAssignment(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, rexecd.RouteExecutionStatus) (*rexecd.RouteExecution, error) {
	return nil, errors.New("not implemented")
}
func (routeExecRepoStub) ListForDriverOperationalDate(context.Context, uuid.UUID, uuid.UUID, time.Time) ([]rexecd.RouteExecution, error) {
	return nil, errors.New("not implemented")
}
func (routeExecRepoStub) ListOpenInterruptedContingencyForOperationalDate(context.Context, uuid.UUID, time.Time) ([]rexecd.RouteExecution, error) {
	return nil, errors.New("not implemented")
}
func (routeExecRepoStub) ListAdmin(context.Context, rexecd.ExecutionListFilter) ([]rexecd.RouteExecution, int, error) {
	return nil, 0, errors.New("not implemented")
}
func (routeExecRepoStub) HasContinuationInFlight(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return false, errors.New("not implemented")
}
func (s routeExecRepoStub) GetInProgressForJourney(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	return s.inProg, s.inProgErr
}
func (s routeExecRepoStub) GetLatestForJourney(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	return s.latest, s.latestErr
}

func TestOperationalContextAdapter_NilDeps(t *testing.T) {
	t.Parallel()
	ad := NewOperationalContextAdapter(nil, nil)
	_, err := ad.ResolveOperationalContext(context.Background(), uuid.New(), uuid.New())
	require.ErrorIs(t, err, tdomain.ErrTelemetryVehicleUnresolved)
}

func TestOperationalContextAdapter_NoActiveJourney(t *testing.T) {
	t.Parallel()
	ad := NewOperationalContextAdapter(journeyRepoStub{}, routeExecRepoStub{})
	_, err := ad.ResolveOperationalContext(context.Background(), uuid.New(), uuid.New())
	require.ErrorIs(t, err, tdomain.ErrNoActiveJourney)
}

func TestOperationalContextAdapter_TrailOnlyBetweenExecutions(t *testing.T) {
	t.Parallel()
	jid := uuid.New()
	did := uuid.New()
	vid := uuid.New()
	jr := journeyRepoStub{active: &rexecd.DriverJourney{ID: jid}}
	latest := &rexecd.RouteExecution{
		ID: uuid.New(), JourneyID: jid, EffectiveVehicleID: vid, EffectiveDriverID: did,
		Status: rexecd.ExecCompleted, EndedAt: ptrTime(time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)),
	}
	ad := NewOperationalContextAdapter(jr, routeExecRepoStub{inProg: nil, latest: latest})
	op, err := ad.ResolveOperationalContext(context.Background(), uuid.New(), did)
	require.NoError(t, err)
	require.Equal(t, tdomain.IngestModeTrailOnly, op.Mode)
	require.Equal(t, vid, op.VehicleID)
	require.NotNil(t, op.IgnoreTrailAtOrBefore)
}

func ptrTime(t time.Time) *time.Time { return &t }

func TestOperationalContextAdapter_LiveAndTrailInProgress(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	did := uuid.New()
	jid := uuid.New()
	vid := uuid.New()
	jr := journeyRepoStub{active: &rexecd.DriverJourney{ID: jid}}
	ex := &rexecd.RouteExecution{ID: uuid.New(), JourneyID: jid, EffectiveVehicleID: vid, EffectiveDriverID: did}
	ad := NewOperationalContextAdapter(jr, routeExecRepoStub{inProg: ex})
	op, err := ad.ResolveOperationalContext(context.Background(), tid, did)
	require.NoError(t, err)
	require.Equal(t, tdomain.IngestModeLiveAndTrail, op.Mode)
	require.Equal(t, jid, op.JourneyID)
	require.Equal(t, vid, op.VehicleID)
}

func TestOperationalContextAdapter_NoVehicleBeforeFirstRoute(t *testing.T) {
	t.Parallel()
	jid := uuid.New()
	did := uuid.New()
	jr := journeyRepoStub{active: &rexecd.DriverJourney{ID: jid}}
	ad := NewOperationalContextAdapter(jr, routeExecRepoStub{inProg: nil, latest: nil})
	_, err := ad.ResolveOperationalContext(context.Background(), uuid.New(), did)
	require.ErrorIs(t, err, tdomain.ErrTelemetryVehicleUnresolved)
}

func TestOperationalContextAdapter_ExecutionBelongs(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	did := uuid.New()
	jid := uuid.New()
	rxid := uuid.New()
	ex := &rexecd.RouteExecution{ID: rxid, JourneyID: jid, EffectiveDriverID: did}
	ad := NewOperationalContextAdapter(journeyRepoStub{}, routeExecRepoStub{byID: ex})
	require.True(t, ad.ExecutionBelongsToDriverJourney(context.Background(), tid, did, jid, rxid))
}

func TestPostgresTrailGapReader_nilPool(t *testing.T) {
	t.Parallel()
	r := &PostgresTrailGapReader{}
	_, err := r.LastTrailRecordedAt(context.Background(), uuid.New(), uuid.New())
	require.Error(t, err)
}
