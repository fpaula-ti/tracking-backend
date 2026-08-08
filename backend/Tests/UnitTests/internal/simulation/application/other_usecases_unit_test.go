package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/simulation/application"
	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

type fakeStale struct {
	stale bool
	ids   []uuid.UUID
}

func (f fakeStale) HasStaleEntities(context.Context, []domain.InputSnapshot) (bool, []uuid.UUID, error) {
	return f.stale, f.ids, nil
}

func TestGetSimulationUseCase_staleFlag(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	simID := uuid.New()
	entityID := uuid.New()
	repo := &fakeRepo{
		sims:  map[uuid.UUID]*domain.RouteSimulation{simID: {ID: simID, TenantID: tenantID}},
		snaps: []domain.InputSnapshot{{EntityID: entityID, SimulationID: simID}},
	}
	uc := application.NewGetSimulationUseCase(repo, fakeStale{stale: true, ids: []uuid.UUID{entityID}})
	out, err := uc.Execute(context.Background(), tenantID, simID)
	require.NoError(t, err)
	assert.True(t, out.StaleEntitiesDetected)
	assert.Equal(t, []uuid.UUID{entityID}, out.StaleEntityIDs)
}

func TestListSimulationsUseCase(t *testing.T) {
	t.Parallel()
	repo := &listRepo{}
	uc := application.NewListSimulationsUseCase(repo)
	out, err := uc.Execute(context.Background(), application.ListSimulationsInput{
		TenantID: uuid.New(),
		Filter:   domain.SimulationFilter{Limit: 10},
	})
	require.NoError(t, err)
	assert.Equal(t, int64(1), out.Total)
	assert.Len(t, out.Items, 1)
}

type listRepo struct{ fakeRepo }

func (l *listRepo) List(context.Context, uuid.UUID, domain.SimulationFilter) ([]domain.RouteSimulation, int64, error) {
	return []domain.RouteSimulation{{ID: uuid.New()}}, 1, nil
}

func TestPatchSimulationUseCase_validTransition(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	simID := uuid.New()
	repo := &fakeRepo{sims: map[uuid.UUID]*domain.RouteSimulation{
		simID: {ID: simID, TenantID: tenantID, Status: domain.StatusGenerated},
	}}
	uc := application.NewPatchSimulationUseCase(repo, nil)
	out, err := uc.Execute(context.Background(), application.PatchSimulationInput{
		TenantID: tenantID, SimulationID: simID, ToStatus: domain.StatusProposed,
	})
	require.NoError(t, err)
	assert.Equal(t, domain.StatusProposed, out.Status)
}
