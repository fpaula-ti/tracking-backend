package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

type metricsNotifierStub struct {
	execIDs []uuid.UUID
}

func (s *metricsNotifierStub) EnqueueRouteExecutionEnded(_ context.Context, _, routeExecutionID uuid.UUID) {
	s.execIDs = append(s.execIDs, routeExecutionID)
}

func (s *metricsNotifierStub) EnqueueJourneyEnded(context.Context, uuid.UUID, uuid.UUID) {}

func TestPostExecutionEvent_notifiesMetricsOnRouteEnd(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	uid := uuid.New()
	ex := baseExec(tid, uuid.New(), uuid.New(), uuid.New(), rexecd.ExecInProgress)
	ex.StartedAt = ptrTime(time.Now().UTC().Add(-30 * time.Minute))
	xr := &xrMut{ex: ex}
	notifier := &metricsNotifierStub{}
	uc := NewPostExecutionEventUseCase(
		passthroughTx{},
		&postJrStub{j: &rexecd.DriverJourney{ID: ex.JourneyID}},
		xr,
		&evMem{},
		drvStub{brief: &rexecd.DriverBrief{ID: ex.EffectiveDriverID, Status: "active"}},
		tenantStatusStub{status: "active"},
		pubVerStub{v: 1}, ppStub{}, gateOK{},
		WithTelemetryMetricsNotifier(notifier),
	)
	_, created, patched, err := uc.Execute(context.Background(), tid, uid, ex.ID, PostExecutionEventInput{
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: time.Now().UTC(),
		EventType:        rexecd.EventRouteEnd,
	})
	require.NoError(t, err)
	require.True(t, created)
	require.NotNil(t, patched)
	require.Len(t, notifier.execIDs, 1)
	require.Equal(t, ex.ID, notifier.execIDs[0])
}

func ptrTime(t time.Time) *time.Time { return &t }
