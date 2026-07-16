package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/simulation/application"
	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

func TestInProcessGenerationRunner_enqueues(t *testing.T) {
	tenantID := uuid.New()
	simID := uuid.New()
	repo := &fakeRepo{sims: map[uuid.UUID]*domain.RouteSimulation{
		simID: {ID: simID, TenantID: tenantID, ClientID: uuid.New(), InputRouteIDs: []uuid.UUID{uuid.New()}, Parameters: []byte(`{}`)},
	}}
	gen := application.NewGenerateSimulationUseCase(repo, &fakeRoutes{}, &fakePassengers{}, fakeBaseline{}, fakeRouting{})
	runner := application.NewInProcessGenerationRunner(gen)
	require.NoError(t, runner.EnqueueGeneration(context.Background(), tenantID, simID))
	time.Sleep(200 * time.Millisecond)
	assert.NotNil(t, repo.result)
}

func TestImplementationTicker_RunOnce(t *testing.T) {
	tenantID := uuid.New()
	simID := uuid.New()
	sim := domain.RouteSimulation{ID: simID, TenantID: tenantID, Status: domain.StatusScheduled, CreatedBy: uuid.New()}
	repo := &scheduledRepo{
		fakeRepo: fakeRepo{
			sims:   map[uuid.UUID]*domain.RouteSimulation{simID: &sim},
			result: &domain.SimulationResult{TenantID: tenantID, SimulationID: simID},
		},
		due: []domain.RouteSimulation{sim},
	}
	uc := application.NewImplementDueSimulationsUseCase(repo, &fakeApplier{}, &fakePush{}, nil)
	ticker := application.NewImplementationTicker(uc, time.Hour)
	require.NoError(t, ticker.RunOnce(context.Background()))
}
