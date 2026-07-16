package infrastructure

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	costd "github.com/FlavioVilaca/tracking/internal/cost/domain"
	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

type journeyRepoStub struct {
	active *rexecd.DriverJourney
	err    error
}

func (s journeyRepoStub) InsertJourney(context.Context, *rexecd.DriverJourney) error {
	panic("unexpected")
}
func (s journeyRepoStub) GetJourneyByID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverJourney, error) {
	panic("unexpected")
}
func (s journeyRepoStub) GetActiveForDriver(_ context.Context, _, _ uuid.UUID) (*rexecd.DriverJourney, error) {
	return s.active, s.err
}
func (s journeyRepoStub) GetByDriverAndDate(context.Context, uuid.UUID, uuid.UUID, time.Time) (*rexecd.DriverJourney, error) {
	panic("unexpected")
}
func (s journeyRepoStub) Close(context.Context, uuid.UUID, uuid.UUID, time.Time, *float64, *float64) (*rexecd.DriverJourney, error) {
	panic("unexpected")
}
func (s journeyRepoStub) HasInProgressExecutions(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	panic("unexpected")
}

type execRepoStub struct {
	inProgress *rexecd.RouteExecution
	latest       *rexecd.RouteExecution
	errInProg    error
	errLatest    error
}

func (s execRepoStub) InsertExecution(context.Context, *rexecd.RouteExecution) error { panic("unexpected") }
func (s execRepoStub) GetByID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	panic("unexpected")
}
func (s execRepoStub) PatchExecution(context.Context, uuid.UUID, uuid.UUID, rexecd.RouteExecutionUpdate) (*rexecd.RouteExecution, error) {
	panic("unexpected")
}
func (s execRepoStub) UpdateAssignment(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, rexecd.RouteExecutionStatus) (*rexecd.RouteExecution, error) {
	panic("unexpected")
}
func (s execRepoStub) ListForDriverOperationalDate(context.Context, uuid.UUID, uuid.UUID, time.Time) ([]rexecd.RouteExecution, error) {
	panic("unexpected")
}
func (execRepoStub) ListOpenInterruptedContingencyForOperationalDate(context.Context, uuid.UUID, time.Time) ([]rexecd.RouteExecution, error) {
	panic("unexpected")
}
func (s execRepoStub) ListAdmin(context.Context, rexecd.ExecutionListFilter) ([]rexecd.RouteExecution, int, error) {
	panic("unexpected")
}
func (s execRepoStub) HasContinuationInFlight(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	panic("unexpected")
}
func (s execRepoStub) GetInProgressForJourney(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	return s.inProgress, s.errInProg
}
func (s execRepoStub) GetLatestForJourney(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	return s.latest, s.errLatest
}

func TestDriverFuelVehicleResolver_InProgressWins(t *testing.T) {
	t.Parallel()
	jid := uuid.New()
	vid := uuid.New()
	jr := journeyRepoStub{active: &rexecd.DriverJourney{ID: jid}}
	xr := execRepoStub{
		inProgress: &rexecd.RouteExecution{EffectiveVehicleID: vid},
	}
	r := NewDriverFuelVehicleResolver(jr, xr)
	got, err := r.ResolveVehicleForDriverFuelLog(context.Background(), uuid.New(), uuid.New())
	if err != nil || got != vid {
		t.Fatalf("got %v err %v want %v", got, err, vid)
	}
}

func TestDriverFuelVehicleResolver_FallbackLatest(t *testing.T) {
	t.Parallel()
	jid := uuid.New()
	vid := uuid.New()
	jr := journeyRepoStub{active: &rexecd.DriverJourney{ID: jid}}
	xr := execRepoStub{
		latest: &rexecd.RouteExecution{EffectiveVehicleID: vid},
	}
	r := NewDriverFuelVehicleResolver(jr, xr)
	got, err := r.ResolveVehicleForDriverFuelLog(context.Background(), uuid.New(), uuid.New())
	if err != nil || got != vid {
		t.Fatalf("got %v err %v want %v", got, err, vid)
	}
}

func TestDriverFuelVehicleResolver_NoJourney(t *testing.T) {
	t.Parallel()
	jr := journeyRepoStub{active: nil}
	xr := execRepoStub{}
	r := NewDriverFuelVehicleResolver(jr, xr)
	_, err := r.ResolveVehicleForDriverFuelLog(context.Background(), uuid.New(), uuid.New())
	if err != costd.ErrNoActiveJourney {
		t.Fatalf("expected ErrNoActiveJourney, got %v", err)
	}
}

func TestDriverFuelVehicleResolver_NoVehicle(t *testing.T) {
	t.Parallel()
	jid := uuid.New()
	jr := journeyRepoStub{active: &rexecd.DriverJourney{ID: jid}}
	xr := execRepoStub{}
	r := NewDriverFuelVehicleResolver(jr, xr)
	_, err := r.ResolveVehicleForDriverFuelLog(context.Background(), uuid.New(), uuid.New())
	if err != costd.ErrNoOperationalVehicle {
		t.Fatalf("expected ErrNoOperationalVehicle, got %v", err)
	}
}

func TestDriverFuelVehicleResolver_NilDeps(t *testing.T) {
	t.Parallel()
	r := NewDriverFuelVehicleResolver(nil, nil)
	_, err := r.ResolveVehicleForDriverFuelLog(context.Background(), uuid.New(), uuid.New())
	if err != costd.ErrNoOperationalVehicle {
		t.Fatalf("expected ErrNoOperationalVehicle, got %v", err)
	}
}
