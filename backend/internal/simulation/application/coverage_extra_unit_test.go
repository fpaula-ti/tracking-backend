package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/simulation/application"
	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

type failingRouting struct{}

func (failingRouting) RouteGeometry(context.Context, []domain.LatLng) (string, float64, float64, error) {
	return "", 0, 0, errors.New("routing down")
}

type zeroBaseline struct{}

func (zeroBaseline) LatestCostPerKm(context.Context, uuid.UUID, uuid.UUID) (decimal.Decimal, bool, error) {
	return decimal.Zero, false, nil
}

func TestGenerateSimulationUseCase_routingFallback(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	simID := uuid.New()
	routeID := uuid.New()
	repo := &fakeRepo{sims: map[uuid.UUID]*domain.RouteSimulation{
		simID: {
			ID: simID, TenantID: tenantID, ClientID: uuid.New(), InputRouteIDs: []uuid.UUID{routeID},
			Parameters: []byte(`{"max_routes":1}`),
		},
	}}
	routes := &fakeRoutes{routes: []domain.RouteInput{{
		ID: routeID, TotalKm: 10, DepotLat: 0, DepotLng: 0, UpdatedAt: time.Now().UTC(),
	}}}
	passengers := &fakePassengers{items: []domain.PassengerInput{
		{RouteID: routeID, Lat: 0.001, Lng: 0},
		{RouteID: routeID, Lat: 0.002, Lng: 0.001},
	}}
	uc := application.NewGenerateSimulationUseCase(repo, routes, passengers, zeroBaseline{}, failingRouting{})
	require.NoError(t, uc.Run(context.Background(), tenantID, simID))
	require.NotNil(t, repo.result.KmAfter)
}

func TestPatchSimulationUseCase_discardWithReason(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	simID := uuid.New()
	reason := "obsolete"
	repo := &fakeRepo{sims: map[uuid.UUID]*domain.RouteSimulation{
		simID: {ID: simID, TenantID: tenantID, Status: domain.StatusGenerated},
	}}
	uc := application.NewPatchSimulationUseCase(repo, nil)
	out, err := uc.Execute(context.Background(), application.PatchSimulationInput{
		TenantID: tenantID, SimulationID: simID, ToStatus: domain.StatusDiscarded, DiscardReason: &reason,
	})
	require.NoError(t, err)
	require.Equal(t, domain.StatusDiscarded, out.Status)
}

func TestImplementDueSimulationsUseCase_continuesOnError(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	okID := uuid.New()
	badID := uuid.New()
	okSim := domain.RouteSimulation{ID: okID, TenantID: tenantID, Status: domain.StatusScheduled, CreatedBy: uuid.New()}
	badSim := domain.RouteSimulation{ID: badID, TenantID: tenantID, Status: domain.StatusScheduled, CreatedBy: uuid.New()}
	repo := &partialResultRepo{
		fakeRepo: fakeRepo{
			sims: map[uuid.UUID]*domain.RouteSimulation{okID: &okSim, badID: &badSim},
		},
		due: []domain.RouteSimulation{badSim, okSim},
	}
	push := &fakePush{}
	uc := application.NewImplementDueSimulationsUseCase(repo, &fakeApplier{}, push, nil)
	require.NoError(t, uc.RunOnce(context.Background(), time.Now().UTC()))
	updated, _ := repo.GetByID(context.Background(), tenantID, okID)
	require.Equal(t, domain.StatusImplemented, updated.Status)
}

type partialResultRepo struct {
	fakeRepo
	due []domain.RouteSimulation
}

func (r *partialResultRepo) GetResult(_ context.Context, tenantID, simID uuid.UUID) (*domain.SimulationResult, error) {
	if simID == r.due[0].ID {
		return nil, domain.ErrSimulationResultNotFound
	}
	return &domain.SimulationResult{TenantID: tenantID, SimulationID: simID}, nil
}

func (r *partialResultRepo) GetScheduledDue(context.Context, time.Time) ([]domain.RouteSimulation, error) {
	return r.due, nil
}

func TestImplementationTicker_StartAndStop(t *testing.T) {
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
	ticker := application.NewImplementationTicker(uc, 50*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	ticker.Start(ctx)
	time.Sleep(120 * time.Millisecond)
	cancel()
	ticker.Stop()
}

func TestImplementDueSimulationsUseCase_skipsAlreadyImplemented(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	simID := uuid.New()
	implementedAt := time.Now().UTC().Add(-time.Hour)
	sim := domain.RouteSimulation{
		ID: simID, TenantID: tenantID, Status: domain.StatusScheduled,
		ImplementedAt: &implementedAt, CreatedBy: uuid.New(),
	}
	repo := &scheduledRepo{
		fakeRepo: fakeRepo{
			sims:   map[uuid.UUID]*domain.RouteSimulation{simID: &sim},
			result: &domain.SimulationResult{TenantID: tenantID, SimulationID: simID},
		},
		due: []domain.RouteSimulation{sim},
	}
	push := &fakePush{}
	uc := application.NewImplementDueSimulationsUseCase(repo, &fakeApplier{}, push, nil)
	require.NoError(t, uc.RunOnce(context.Background(), time.Now().UTC()))
	require.False(t, push.called)
}

func TestPatchSimulationUseCase_requiresPDF(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	simID := uuid.New()
	repo := &fakeRepo{sims: map[uuid.UUID]*domain.RouteSimulation{
		simID: {ID: simID, TenantID: tenantID, Status: domain.StatusProposed},
	}}
	uc := application.NewPatchSimulationUseCase(repo, nil)
	_, err := uc.Execute(context.Background(), application.PatchSimulationInput{
		TenantID: tenantID, SimulationID: simID, ToStatus: domain.StatusPendingFactoryApproval,
	})
	require.ErrorIs(t, err, domain.ErrPDFRequired)
}

func TestGetSimulationUseCase_withoutStaleDetector(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	simID := uuid.New()
	repo := &fakeRepo{sims: map[uuid.UUID]*domain.RouteSimulation{simID: {ID: simID, TenantID: tenantID}}}
	uc := application.NewGetSimulationUseCase(repo, nil)
	out, err := uc.Execute(context.Background(), tenantID, simID)
	require.NoError(t, err)
	require.False(t, out.StaleEntitiesDetected)
}

func TestInProcessGenerationRunner_nilRunner(t *testing.T) {
	var runner *application.InProcessGenerationRunner
	err := runner.EnqueueGeneration(context.Background(), uuid.New(), uuid.New())
	require.Error(t, err)
}

func TestGenerateSimulationUseCase_emptyPassengers(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	simID := uuid.New()
	routeID := uuid.New()
	repo := &fakeRepo{sims: map[uuid.UUID]*domain.RouteSimulation{
		simID: {ID: simID, TenantID: tenantID, ClientID: uuid.New(), InputRouteIDs: []uuid.UUID{routeID}, Parameters: []byte(`{}`)},
	}}
	routes := &fakeRoutes{routes: []domain.RouteInput{{ID: routeID, TotalKm: 5, UpdatedAt: time.Now().UTC()}}}
	uc := application.NewGenerateSimulationUseCase(repo, routes, &fakePassengers{}, fakeBaseline{}, nil)
	require.NoError(t, uc.Run(context.Background(), tenantID, simID))
	require.NotNil(t, repo.result.KmBefore)
}

func TestCreateSimulationUseCase_invalidName(t *testing.T) {
	t.Parallel()
	uc := application.NewCreateSimulationUseCase(&fakeRepo{}, &fakeRoutes{}, &fakePassengers{}, &fakeVehicles{}, nil, nil)
	_, err := uc.Execute(context.Background(), application.CreateSimulationInput{
		TenantID: uuid.New(), ClientID: uuid.New(), Name: "", SimulationType: domain.SimTypeMerge,
		InputRouteIDs: []uuid.UUID{uuid.New()}, CreatedBy: uuid.New(),
	})
	require.ErrorIs(t, err, domain.ErrInvalidSimulationName)
}

func TestPatchSimulationUseCase_scheduleApproved(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	simID := uuid.New()
	scheduled := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	repo := &fakeRepo{sims: map[uuid.UUID]*domain.RouteSimulation{
		simID: {ID: simID, TenantID: tenantID, Status: domain.StatusApproved},
	}}
	uc := application.NewPatchSimulationUseCase(repo, nil)
	out, err := uc.Execute(context.Background(), application.PatchSimulationInput{
		TenantID: tenantID, SimulationID: simID, ToStatus: domain.StatusScheduled, ScheduledImplementOn: &scheduled,
	})
	require.NoError(t, err)
	require.Equal(t, domain.StatusScheduled, out.Status)
}
