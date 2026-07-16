package application

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

type auditRecorderSpy struct {
	events []auditdomain.Event
}

func (s *auditRecorderSpy) Record(_ context.Context, e auditdomain.Event) {
	s.events = append(s.events, e)
}

func TestRecordCostAudit_OnCreate(t *testing.T) {
	t.Parallel()
	rec := &auditRecorderSpy{}
	repo := newMemRepo()
	uc := NewCreateWebFuelSupplyUseCase(repo, rec, nil)
	tenant := uuid.New()
	user := uuid.New()
	ctx := middleware.WithUserRole(context.Background(), "operations")
	_, created, err := uc.Execute(ctx, tenant, user, CreateWebFuelSupplyInput{
		VehicleID:     uuid.New(),
		Liters:        30,
		Amount:        150,
		OdometerKm:    1000,
		OccurredAt:    time.Now().UTC(),
		ClientEventID: uuid.New(),
	})
	require.NoError(t, err)
	require.True(t, created)
	require.Len(t, rec.events, 1)
	require.Equal(t, "create", rec.events[0].Action)
	require.Equal(t, "cost_event", rec.events[0].EntityType)
	require.Equal(t, "operations", rec.events[0].ActorRole)
	var extra map[string]any
	require.NoError(t, json.Unmarshal(rec.events[0].DiffJSON, &extra))
	require.Equal(t, "fuel_supply", extra["event_type"])
}

func TestRecordCostAudit_NilRecorderNoOp(t *testing.T) {
	t.Parallel()
	uc := NewCreateWebFuelSupplyUseCase(newMemRepo(), nil, nil)
	_, _, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), CreateWebFuelSupplyInput{
		VehicleID: uuid.New(), Liters: 1, Amount: 1, OdometerKm: 1,
		OccurredAt: time.Now().UTC(), ClientEventID: uuid.New(),
	})
	require.NoError(t, err)
}
