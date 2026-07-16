package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

type assumeXrCalls struct {
	origin       *rexecd.RouteExecution
	insertedCopy rexecd.RouteExecution
	getCalls     int
}

func (x *assumeXrCalls) InsertExecution(_ context.Context, row *rexecd.RouteExecution) error {
	x.insertedCopy = *row
	return nil
}
func (x *assumeXrCalls) GetByID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	x.getCalls++
	if x.getCalls == 1 {
		return x.origin, nil
	}
	out := x.insertedCopy
	return &out, nil
}
func (x *assumeXrCalls) PatchExecution(context.Context, uuid.UUID, uuid.UUID, rexecd.RouteExecutionUpdate) (*rexecd.RouteExecution, error) {
	panic("ni")
}
func (x *assumeXrCalls) UpdateAssignment(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, rexecd.RouteExecutionStatus) (*rexecd.RouteExecution, error) {
	panic("ni")
}
func (x *assumeXrCalls) ListForDriverOperationalDate(context.Context, uuid.UUID, uuid.UUID, time.Time) ([]rexecd.RouteExecution, error) {
	panic("ni")
}
func (*assumeXrCalls) ListOpenInterruptedContingencyForOperationalDate(context.Context, uuid.UUID, time.Time) ([]rexecd.RouteExecution, error) {
	panic("ni")
}
func (x *assumeXrCalls) ListAdmin(context.Context, rexecd.ExecutionListFilter) ([]rexecd.RouteExecution, int, error) {
	panic("ni")
}
func (x *assumeXrCalls) HasContinuationInFlight(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return false, nil
}
func (x *assumeXrCalls) GetInProgressForJourney(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	panic("ni")
}
func (x *assumeXrCalls) GetLatestForJourney(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	panic("ni")
}

type assumeJrStub struct {
	j *rexecd.DriverJourney
}

func (a *assumeJrStub) InsertJourney(context.Context, *rexecd.DriverJourney) error { panic("ni") }
func (a *assumeJrStub) GetJourneyByID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverJourney, error) {
	panic("ni")
}
func (a *assumeJrStub) GetActiveForDriver(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverJourney, error) {
	return a.j, nil
}
func (a *assumeJrStub) GetByDriverAndDate(context.Context, uuid.UUID, uuid.UUID, time.Time) (*rexecd.DriverJourney, error) {
	panic("ni")
}
func (a *assumeJrStub) Close(context.Context, uuid.UUID, uuid.UUID, time.Time, *float64, *float64) (*rexecd.DriverJourney, error) {
	panic("ni")
}
func (a *assumeJrStub) HasInProgressExecutions(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	panic("ni")
}

func TestAssumeRouteExecution_success(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	opDay := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	veh := uuid.New()
	originID := uuid.New()
	driverUser := uuid.New()
	driverID := uuid.New()
	activeJ := rexecd.DriverJourney{ID: uuid.New(), OperationalDate: opDay}
	origin := rexecd.RouteExecution{
		ID: originID, TenantID: tid, OperationalDate: opDay,
		Status:                rexecd.ExecInterruptedContingency,
		EffectiveVehicleID:    veh,
		RoutePublishedVersion: ptrInt(3),
	}
	xr := &assumeXrCalls{origin: &origin}
	uc := NewAssumeRouteExecutionUseCase(
		passthroughTx{},
		&assumeJrStub{j: &activeJ},
		xr,
		drvStub{brief: &rexecd.DriverBrief{ID: driverID, Status: "active"}},
		vehStub{v: &rexecd.VehicleBrief{ID: veh, Status: "active"}},
		tenantStatusStub{status: "active"},
	)
	out, err := uc.Execute(context.Background(), tid, driverUser, originID, AssumeRouteExecutionInput{})
	require.NoError(t, err)
	require.Equal(t, rexecd.ExecPlanned, out.Status)
	require.NotNil(t, out.ContingenciaRef)
	require.Equal(t, originID, *out.ContingenciaRef)
	require.Equal(t, driverID, out.EffectiveDriverID)
}

func ptrInt(v int) *int { return &v }
