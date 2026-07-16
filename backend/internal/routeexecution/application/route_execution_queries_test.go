package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

type queryExecRepoStub struct {
	byID       *rexecd.RouteExecution
	listDriver []rexecd.RouteExecution
	listOpen   []rexecd.RouteExecution
	listAdmin  []rexecd.RouteExecution
	listTotal  int
}

func (q *queryExecRepoStub) InsertExecution(context.Context, *rexecd.RouteExecution) error {
	panic("ni")
}
func (q *queryExecRepoStub) GetByID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	return q.byID, nil
}
func (q *queryExecRepoStub) PatchExecution(context.Context, uuid.UUID, uuid.UUID, rexecd.RouteExecutionUpdate) (*rexecd.RouteExecution, error) {
	panic("ni")
}
func (q *queryExecRepoStub) UpdateAssignment(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, rexecd.RouteExecutionStatus) (*rexecd.RouteExecution, error) {
	panic("ni")
}
func (q *queryExecRepoStub) ListForDriverOperationalDate(context.Context, uuid.UUID, uuid.UUID, time.Time) ([]rexecd.RouteExecution, error) {
	return q.listDriver, nil
}
func (q *queryExecRepoStub) ListOpenInterruptedContingencyForOperationalDate(context.Context, uuid.UUID, time.Time) ([]rexecd.RouteExecution, error) {
	return q.listOpen, nil
}
func (q *queryExecRepoStub) ListAdmin(context.Context, rexecd.ExecutionListFilter) ([]rexecd.RouteExecution, int, error) {
	return q.listAdmin, q.listTotal, nil
}
func (q *queryExecRepoStub) HasContinuationInFlight(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	panic("ni")
}
func (q *queryExecRepoStub) GetInProgressForJourney(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	panic("ni")
}
func (q *queryExecRepoStub) GetLatestForJourney(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	panic("ni")
}

func TestListRouteExecutionsAdminUseCase(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	items := []rexecd.RouteExecution{{ID: uuid.New(), TenantID: tid}}
	stub := &queryExecRepoStub{listAdmin: items, listTotal: 42}
	out, total, err := NewListRouteExecutionsAdminUseCase(stub).Execute(context.Background(), rexecd.ExecutionListFilter{TenantID: tid})
	require.NoError(t, err)
	require.Equal(t, 42, total)
	require.Len(t, out, 1)
}

func TestGetRouteExecutionDriver_forbiddenOwner(t *testing.T) {
	t.Parallel()
	ex := rexecd.RouteExecution{
		ID: uuid.New(), EffectiveDriverID: uuid.New(),
	}
	stub := &queryExecRepoStub{byID: &ex}
	_, err := NewGetRouteExecutionDriverUseCase(stub, drvStub{brief: &rexecd.DriverBrief{ID: uuid.New(), Status: "active"}}).
		Execute(context.Background(), uuid.New(), uuid.New(), ex.ID)
	var coded *rexecd.CodedError
	require.ErrorAs(t, err, &coded)
	require.Equal(t, rexecd.ErrCodeForbiddenExecutionOwnership, coded.Code)
}

type journeyActiveStub struct {
	active *rexecd.DriverJourney
}

func (journeyActiveStub) InsertJourney(context.Context, *rexecd.DriverJourney) error { panic("ni") }
func (journeyActiveStub) GetJourneyByID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverJourney, error) {
	panic("ni")
}
func (j journeyActiveStub) GetActiveForDriver(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverJourney, error) {
	return j.active, nil
}
func (journeyActiveStub) GetByDriverAndDate(context.Context, uuid.UUID, uuid.UUID, time.Time) (*rexecd.DriverJourney, error) {
	panic("ni")
}
func (journeyActiveStub) Close(context.Context, uuid.UUID, uuid.UUID, time.Time, *float64, *float64) (*rexecd.DriverJourney, error) {
	panic("ni")
}
func (journeyActiveStub) HasInProgressExecutions(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	panic("ni")
}

func TestListMyRouteExecutions_mergesOpenContingencyWhenJourneyActive(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	did := uuid.New()
	opDay := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	own := rexecd.RouteExecution{
		ID: uuid.New(), TenantID: tid, EffectiveDriverID: did,
		CreatedAt: time.Date(2026, 11, 2, 8, 0, 0, 0, time.UTC),
	}
	peer := rexecd.RouteExecution{
		ID: uuid.New(), TenantID: tid, EffectiveDriverID: uuid.New(),
		CreatedAt: time.Date(2026, 11, 2, 7, 0, 0, 0, time.UTC),
	}
	xr := &queryExecRepoStub{
		listDriver: []rexecd.RouteExecution{own},
		listOpen:   []rexecd.RouteExecution{peer},
	}
	jr := journeyActiveStub{active: &rexecd.DriverJourney{OperationalDate: opDay}}
	dr := drvStub{brief: &rexecd.DriverBrief{ID: did, Status: "active"}}
	out, err := NewListMyRouteExecutionsUseCase(xr, jr, dr).Execute(context.Background(), tid, uuid.New(), opDay)
	require.NoError(t, err)
	require.Len(t, out, 2)
	require.Equal(t, peer.ID, out[0].ID)
	require.Equal(t, own.ID, out[1].ID)
}

func TestListMyRouteExecutions_skipsContingencyMergeWithoutActiveJourney(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	did := uuid.New()
	opDay := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	own := rexecd.RouteExecution{ID: uuid.New(), TenantID: tid, EffectiveDriverID: did}
	xr := &queryExecRepoStub{listDriver: []rexecd.RouteExecution{own}, listOpen: []rexecd.RouteExecution{{ID: uuid.New()}}}
	jr := journeyActiveStub{active: nil}
	dr := drvStub{brief: &rexecd.DriverBrief{ID: did, Status: "active"}}
	out, err := NewListMyRouteExecutionsUseCase(xr, jr, dr).Execute(context.Background(), tid, uuid.New(), opDay)
	require.NoError(t, err)
	require.Len(t, out, 1)
	require.Equal(t, own.ID, out[0].ID)
}

func TestMergeRouteExecutionsByID_dedupesAndSorts(t *testing.T) {
	t.Parallel()
	a := uuid.New()
	b := uuid.New()
	x1 := rexecd.RouteExecution{ID: a, CreatedAt: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)}
	x2 := rexecd.RouteExecution{ID: b, CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	xDup := rexecd.RouteExecution{ID: a, CreatedAt: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)}
	out := mergeRouteExecutionsByID([]rexecd.RouteExecution{x1}, []rexecd.RouteExecution{x2, xDup})
	require.Len(t, out, 2)
	require.Equal(t, b, out[0].ID)
	require.Equal(t, a, out[1].ID)
}

func TestGetRouteExecutionAdminUseCase(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	exID := uuid.New()
	ex := rexecd.RouteExecution{ID: exID, TenantID: tid, Status: rexecd.ExecPlanned}
	stub := &queryExecRepoStub{byID: &ex}
	out, err := NewGetRouteExecutionAdminUseCase(stub).Execute(context.Background(), tid, exID)
	require.NoError(t, err)
	require.Equal(t, exID, out.ID)
}

func TestGetRouteExecutionAdmin_notFound(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	stub := &queryExecRepoStub{byID: nil}
	_, err := NewGetRouteExecutionAdminUseCase(stub).Execute(context.Background(), tid, uuid.New())
	var coded *rexecd.CodedError
	require.ErrorAs(t, err, &coded)
	require.Equal(t, rexecd.ErrCodeRouteExecutionNotFound, coded.Code)
}
