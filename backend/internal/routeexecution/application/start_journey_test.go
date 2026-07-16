package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

type sjTzStub struct{}

func (sjTzStub) GetTenantTimezone(context.Context, uuid.UUID) (string, error) {
	return "America/Sao_Paulo", nil
}

type sjJrMem struct {
	byID map[uuid.UUID]*rexecd.DriverJourney
}

func newSJJR() *sjJrMem {
	return &sjJrMem{byID: make(map[uuid.UUID]*rexecd.DriverJourney)}
}

func (m *sjJrMem) InsertJourney(_ context.Context, j *rexecd.DriverJourney) error {
	cp := *j
	m.byID[j.ID] = &cp
	return nil
}
func (m *sjJrMem) GetJourneyByID(_ context.Context, tenantID, journeyID uuid.UUID) (*rexecd.DriverJourney, error) {
	if j, ok := m.byID[journeyID]; ok && j.TenantID == tenantID {
		return j, nil
	}
	return nil, nil
}
func (m *sjJrMem) GetActiveForDriver(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverJourney, error) {
	return nil, nil
}
func (m *sjJrMem) GetByDriverAndDate(context.Context, uuid.UUID, uuid.UUID, time.Time) (*rexecd.DriverJourney, error) {
	return nil, nil
}
func (m *sjJrMem) Close(context.Context, uuid.UUID, uuid.UUID, time.Time, *float64, *float64) (*rexecd.DriverJourney, error) {
	panic("ni")
}
func (m *sjJrMem) HasInProgressExecutions(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	panic("ni")
}

type sjEvMem struct{}

func (sjEvMem) FindByClientEventID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.ExecutionEvent, error) {
	return nil, nil
}
func (sjEvMem) InsertEvent(context.Context, *rexecd.ExecutionEvent) error { return nil }
func (sjEvMem) ListPassengerIDsBoardingResolvedForExecution(context.Context, uuid.UUID, uuid.UUID) ([]uuid.UUID, error) {
	return nil, nil
}

func TestStartJourney_success(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	drvID := uuid.New()
	ref := time.Now().UTC()
	expectedDay, err := operationalDateUTC(ref, "America/Sao_Paulo")
	require.NoError(t, err)

	jr := newSJJR()
	uc := NewStartJourneyUseCase(passthroughTx{}, jr, sjEvMem{}, sjTzStub{}, tenantStatusStub{status: "active"})
	out, err := uc.Execute(context.Background(), tid, drvID, StartJourneyInput{
		OperationalDate: expectedDay,
		StartedAt:       ref,
	})
	require.NoError(t, err)
	require.Equal(t, rexecd.JourneyActive, out.Status)
	require.Equal(t, drvID, out.DriverID)
	require.NotNil(t, jr.byID[out.ID])
}

func TestStartJourney_rejectsActiveEnvelope(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	drvID := uuid.New()
	ref := time.Now().UTC()
	day, err := operationalDateUTC(ref, "America/Sao_Paulo")
	require.NoError(t, err)

	jr := newSJJR()
	// Simulate already active journey returned by repo
	activeID := uuid.New()
	jr.byID[activeID] = &rexecd.DriverJourney{ID: activeID, DriverID: drvID, TenantID: tid, Status: rexecd.JourneyActive}

	// Override GetActive to return journey
	activeJr := &sjJrWithActive{inner: jr, active: jr.byID[activeID]}
	uc := NewStartJourneyUseCase(passthroughTx{}, activeJr, sjEvMem{}, sjTzStub{}, tenantStatusStub{status: "active"})
	_, err = uc.Execute(context.Background(), tid, drvID, StartJourneyInput{
		OperationalDate: day,
		StartedAt:       ref,
	})
	var coded *rexecd.CodedError
	require.ErrorAs(t, err, &coded)
	require.Equal(t, rexecd.ErrCodeJourneyAlreadyActive, coded.Code)
}

type sjJrWithActive struct {
	inner  *sjJrMem
	active *rexecd.DriverJourney
}

func (s *sjJrWithActive) InsertJourney(ctx context.Context, j *rexecd.DriverJourney) error {
	return s.inner.InsertJourney(ctx, j)
}
func (s *sjJrWithActive) GetJourneyByID(ctx context.Context, tenantID, journeyID uuid.UUID) (*rexecd.DriverJourney, error) {
	return s.inner.GetJourneyByID(ctx, tenantID, journeyID)
}
func (s *sjJrWithActive) GetActiveForDriver(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverJourney, error) {
	return s.active, nil
}
func (s *sjJrWithActive) GetByDriverAndDate(ctx context.Context, tenantID, driverID uuid.UUID, d time.Time) (*rexecd.DriverJourney, error) {
	return s.inner.GetByDriverAndDate(ctx, tenantID, driverID, d)
}
func (s *sjJrWithActive) Close(context.Context, uuid.UUID, uuid.UUID, time.Time, *float64, *float64) (*rexecd.DriverJourney, error) {
	panic("ni")
}
func (s *sjJrWithActive) HasInProgressExecutions(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	panic("ni")
}
