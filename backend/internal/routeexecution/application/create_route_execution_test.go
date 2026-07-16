package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

type gateErr struct{}

func (gateErr) AssertOperableForExecutionStart(context.Context, uuid.UUID, uuid.UUID) error {
	return errors.New("not operable")
}

type gateOK struct{}

func (gateOK) AssertOperableForExecutionStart(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}

type createJrStub struct {
	j *rexecd.DriverJourney
}

func (c *createJrStub) InsertJourney(context.Context, *rexecd.DriverJourney) error { panic("ni") }
func (c *createJrStub) GetJourneyByID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverJourney, error) {
	panic("ni")
}
func (c *createJrStub) GetActiveForDriver(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverJourney, error) {
	return c.j, nil
}
func (c *createJrStub) GetByDriverAndDate(context.Context, uuid.UUID, uuid.UUID, time.Time) (*rexecd.DriverJourney, error) {
	panic("ni")
}
func (c *createJrStub) Close(context.Context, uuid.UUID, uuid.UUID, time.Time, *float64, *float64) (*rexecd.DriverJourney, error) {
	panic("ni")
}
func (c *createJrStub) HasInProgressExecutions(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	panic("ni")
}

type createXrStub struct {
	insertErr error
	lastID    uuid.UUID
	cached    *rexecd.RouteExecution
}

func (x *createXrStub) InsertExecution(_ context.Context, row *rexecd.RouteExecution) error {
	if x.insertErr != nil {
		return x.insertErr
	}
	cp := *row
	x.cached = &cp
	return nil
}

func (x *createXrStub) GetByID(_ context.Context, _ uuid.UUID, id uuid.UUID) (*rexecd.RouteExecution, error) {
	x.lastID = id
	if x.cached == nil {
		return nil, nil
	}
	out := *x.cached
	out.ID = id
	return &out, nil
}
func (x *createXrStub) PatchExecution(context.Context, uuid.UUID, uuid.UUID, rexecd.RouteExecutionUpdate) (*rexecd.RouteExecution, error) {
	panic("ni")
}
func (x *createXrStub) UpdateAssignment(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, rexecd.RouteExecutionStatus) (*rexecd.RouteExecution, error) {
	panic("ni")
}
func (x *createXrStub) ListForDriverOperationalDate(context.Context, uuid.UUID, uuid.UUID, time.Time) ([]rexecd.RouteExecution, error) {
	panic("ni")
}
func (*createXrStub) ListOpenInterruptedContingencyForOperationalDate(context.Context, uuid.UUID, time.Time) ([]rexecd.RouteExecution, error) {
	panic("ni")
}
func (x *createXrStub) ListAdmin(context.Context, rexecd.ExecutionListFilter) ([]rexecd.RouteExecution, int, error) {
	panic("ni")
}
func (x *createXrStub) HasContinuationInFlight(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	panic("ni")
}
func (x *createXrStub) GetInProgressForJourney(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	panic("ni")
}
func (x *createXrStub) GetLatestForJourney(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	panic("ni")
}

type drvStub struct {
	brief *rexecd.DriverBrief
}

func (d drvStub) GetByID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
	panic("ni")
}
func (d drvStub) GetByUserID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
	return d.brief, nil
}

type vehStub struct {
	v *rexecd.VehicleBrief
}

func (v vehStub) GetByID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.VehicleBrief, error) {
	return v.v, nil
}

func TestCreateRouteExecution_RejectsInactiveDriver(t *testing.T) {
	t.Parallel()
	uid := uuid.New()
	tid := uuid.New()
	uc := NewCreateRouteExecutionUseCase(
		&createJrStub{j: &rexecd.DriverJourney{ID: uuid.New()}},
		&createXrStub{},
		drvStub{brief: &rexecd.DriverBrief{ID: uuid.New(), Status: "inactive"}},
		vehStub{v: &rexecd.VehicleBrief{ID: uuid.New(), Status: "active"}},
		gateOK{},
		tenantStatusStub{status: "active"},
	)
	_, err := uc.Execute(context.Background(), tid, uid, CreateRouteExecutionInput{
		RouteID:            uuid.New(),
		Direction:          rexecd.DirectionOutbound,
		EffectiveVehicleID: uuid.New(),
	})
	var coded *rexecd.CodedError
	require.ErrorAs(t, err, &coded)
	require.Equal(t, rexecd.ErrCodeDriverInactive, coded.Code)
}

func TestCreateRouteExecution_GateErrorPropagates(t *testing.T) {
	t.Parallel()
	uid := uuid.New()
	j := &rexecd.DriverJourney{ID: uuid.New()}
	vehID := uuid.New()
	uc := NewCreateRouteExecutionUseCase(
		&createJrStub{j: j},
		&createXrStub{},
		drvStub{brief: &rexecd.DriverBrief{ID: uuid.New(), Status: "active"}},
		vehStub{v: &rexecd.VehicleBrief{ID: vehID, Status: "active"}},
		gateErr{},
		tenantStatusStub{status: "active"},
	)
	_, err := uc.Execute(context.Background(), uuid.New(), uid, CreateRouteExecutionInput{
		RouteID:            uuid.New(),
		Direction:          rexecd.DirectionOutbound,
		EffectiveVehicleID: vehID,
	})
	require.Error(t, err)
}

func TestCreateRouteExecution_success(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	uid := uuid.New()
	driverID := uuid.New()
	routeID := uuid.New()
	vehID := uuid.New()
	journey := rexecd.DriverJourney{ID: uuid.New(), TenantID: tid, OperationalDate: time.Now().UTC().Truncate(24 * time.Hour)}
	xr := &createXrStub{}
	uc := NewCreateRouteExecutionUseCase(
		&createJrStub{j: &journey},
		xr,
		drvStub{brief: &rexecd.DriverBrief{ID: driverID, Status: "active"}},
		vehStub{v: &rexecd.VehicleBrief{ID: vehID, Status: "active"}},
		gateOK{},
		tenantStatusStub{status: "active"},
	)
	out, err := uc.Execute(context.Background(), tid, uid, CreateRouteExecutionInput{
		RouteID:            routeID,
		Direction:          rexecd.DirectionInbound,
		EffectiveVehicleID: vehID,
	})
	require.NoError(t, err)
	require.Equal(t, routeID, out.RouteID)
	require.Equal(t, rexecd.ExecPlanned, out.Status)
	require.Equal(t, driverID, out.EffectiveDriverID)
}
