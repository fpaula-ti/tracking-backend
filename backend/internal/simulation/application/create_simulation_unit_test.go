package application_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/simulation/application"
	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

type fakeRepo struct {
	sims   map[uuid.UUID]*domain.RouteSimulation
	result *domain.SimulationResult
	snaps  []domain.InputSnapshot
}

func (f *fakeRepo) Create(_ context.Context, sim *domain.RouteSimulation) error {
	if f.sims == nil {
		f.sims = map[uuid.UUID]*domain.RouteSimulation{}
	}
	cp := *sim
	f.sims[sim.ID] = &cp
	return nil
}
func (f *fakeRepo) GetByID(_ context.Context, tenantID, id uuid.UUID) (*domain.RouteSimulation, error) {
	s, ok := f.sims[id]
	if !ok || s.TenantID != tenantID {
		return nil, domain.ErrSimulationNotFound
	}
	cp := *s
	return &cp, nil
}
func (f *fakeRepo) List(context.Context, uuid.UUID, domain.SimulationFilter) ([]domain.RouteSimulation, int64, error) {
	return nil, 0, nil
}
func (f *fakeRepo) UpdateStatus(_ context.Context, tenantID, id uuid.UUID, t domain.StatusTransition) error {
	s, ok := f.sims[id]
	if !ok || s.TenantID != tenantID {
		return domain.ErrSimulationNotFound
	}
	s.Status = t.To
	return nil
}
func (f *fakeRepo) SaveResult(_ context.Context, result *domain.SimulationResult) error {
	f.result = result
	return nil
}
func (f *fakeRepo) GetResult(_ context.Context, tenantID, simID uuid.UUID) (*domain.SimulationResult, error) {
	if f.result == nil || f.result.TenantID != tenantID || f.result.SimulationID != simID {
		return nil, domain.ErrSimulationResultNotFound
	}
	return f.result, nil
}
func (f *fakeRepo) SetProposalPdfKeys(context.Context, uuid.UUID, uuid.UUID, string, string) error {
	return nil
}
func (f *fakeRepo) SaveInputSnapshots(_ context.Context, snaps []domain.InputSnapshot) error {
	f.snaps = append(f.snaps, snaps...)
	return nil
}
func (f *fakeRepo) GetInputSnapshots(context.Context, uuid.UUID) ([]domain.InputSnapshot, error) {
	return f.snaps, nil
}
func (f *fakeRepo) GetScheduledDue(context.Context, time.Time) ([]domain.RouteSimulation, error) {
	return nil, nil
}
func (f *fakeRepo) MarkImplemented(_ context.Context, tenantID, id, _ uuid.UUID, at time.Time) error {
	s, ok := f.sims[id]
	if !ok || s.TenantID != tenantID {
		return domain.ErrSimulationNotFound
	}
	s.Status = domain.StatusImplemented
	s.ImplementedAt = &at
	return nil
}

type fakeRoutes struct {
	routes []domain.RouteInput
}

func (f *fakeRoutes) GetRoutesForSimulation(_ context.Context, _, _ uuid.UUID, ids []uuid.UUID) ([]domain.RouteInput, error) {
	if len(f.routes) != len(ids) {
		return f.routes, nil
	}
	return f.routes, nil
}

type fakePassengers struct {
	items []domain.PassengerInput
}

func (f *fakePassengers) GetActivePassengersByRoute(context.Context, uuid.UUID, []uuid.UUID) ([]domain.PassengerInput, error) {
	return f.items, nil
}

type fakeVehicles struct {
	cap map[uuid.UUID]int
}

func (f *fakeVehicles) GetCapacities(context.Context, uuid.UUID, []uuid.UUID) (map[uuid.UUID]int, error) {
	return f.cap, nil
}

type fakeJobs struct{ called bool }

func (f *fakeJobs) EnqueueGeneration(context.Context, uuid.UUID, uuid.UUID) error {
	f.called = true
	return nil
}

func TestCreateSimulationUseCase_happyPath(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	clientID := uuid.New()
	routeID := uuid.New()
	vehicleID := uuid.New()
	repo := &fakeRepo{}
	routes := &fakeRoutes{routes: []domain.RouteInput{{
		ID: routeID, ClientID: clientID, VehicleID: vehicleID, TotalKm: 10, UpdatedAt: time.Now().UTC(),
	}}}
	passengers := &fakePassengers{}
	vehicles := &fakeVehicles{cap: map[uuid.UUID]int{vehicleID: 10}}
	jobs := &fakeJobs{}
	uc := application.NewCreateSimulationUseCase(repo, routes, passengers, vehicles, jobs, nil)
	sim, err := uc.Execute(context.Background(), application.CreateSimulationInput{
		TenantID: tenantID, ClientID: clientID, Name: "Test", SimulationType: domain.SimTypeMerge,
		InputRouteIDs: []uuid.UUID{routeID}, CreatedBy: uuid.New(),
	})
	require.NoError(t, err)
	require.NotNil(t, sim)
	assert.True(t, jobs.called)
	assert.NotEmpty(t, repo.snaps)
}

func TestCreateSimulationUseCase_crossClientRoute(t *testing.T) {
	t.Parallel()
	routeID := uuid.New()
	repo := &fakeRepo{}
	routes := &fakeRoutes{routes: nil}
	uc := application.NewCreateSimulationUseCase(repo, routes, &fakePassengers{}, &fakeVehicles{cap: map[uuid.UUID]int{}}, nil, nil)
	_, err := uc.Execute(context.Background(), application.CreateSimulationInput{
		TenantID: uuid.New(), ClientID: uuid.New(), Name: "x", SimulationType: domain.SimTypeMerge,
		InputRouteIDs: []uuid.UUID{routeID}, CreatedBy: uuid.New(),
	})
	assert.ErrorIs(t, err, domain.ErrCrossClientRoute)
}

func TestCreateSimulationUseCase_capacityExceeded(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	clientID := uuid.New()
	routeID := uuid.New()
	vehicleID := uuid.New()
	repo := &fakeRepo{}
	routes := &fakeRoutes{routes: []domain.RouteInput{{ID: routeID, ClientID: clientID, VehicleID: vehicleID, TotalKm: 5, UpdatedAt: time.Now().UTC()}}}
	passengers := &fakePassengers{items: []domain.PassengerInput{
		{RouteID: routeID}, {RouteID: routeID}, {RouteID: routeID},
	}}
	vehicles := &fakeVehicles{cap: map[uuid.UUID]int{vehicleID: 2}}
	uc := application.NewCreateSimulationUseCase(repo, routes, passengers, vehicles, nil, nil)
	_, err := uc.Execute(context.Background(), application.CreateSimulationInput{
		TenantID: tenantID, ClientID: clientID, Name: "cap", SimulationType: domain.SimTypeMerge,
		InputRouteIDs: []uuid.UUID{routeID}, CreatedBy: uuid.New(),
	})
	assert.ErrorIs(t, err, domain.ErrCapacityExceeded)
}

func TestPatchSimulationUseCase_invalidTransition(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	simID := uuid.New()
	repo := &fakeRepo{sims: map[uuid.UUID]*domain.RouteSimulation{
		simID: {ID: simID, TenantID: tenantID, Status: domain.StatusProposed},
	}}
	uc := application.NewPatchSimulationUseCase(repo, nil)
	_, err := uc.Execute(context.Background(), application.PatchSimulationInput{
		TenantID: tenantID, SimulationID: simID, ToStatus: domain.StatusApproved,
	})
	assert.ErrorIs(t, err, domain.ErrInvalidTransition)
}

type fakeBaseline struct{}

func (fakeBaseline) LatestCostPerKm(context.Context, uuid.UUID, uuid.UUID) (decimal.Decimal, bool, error) {
	return decimal.NewFromFloat(3.5), true, nil
}

type fakeRouting struct{}

func (fakeRouting) RouteGeometry(context.Context, []domain.LatLng) (string, float64, float64, error) {
	return "poly", 8.5, 20, nil
}

func TestGenerateSimulationUseCase_savesResult(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	simID := uuid.New()
	clientID := uuid.New()
	routeID := uuid.New()
	repo := &fakeRepo{sims: map[uuid.UUID]*domain.RouteSimulation{
		simID: {
			ID: simID, TenantID: tenantID, ClientID: clientID, Status: domain.StatusGenerated,
			InputRouteIDs: []uuid.UUID{routeID}, Parameters: json.RawMessage(`{"max_routes":1}`),
		},
	}}
	routes := &fakeRoutes{routes: []domain.RouteInput{{
		ID: routeID, VehicleID: uuid.New(), TotalKm: 12, DepotLat: -23.5, DepotLng: -46.6, UpdatedAt: time.Now().UTC(),
	}}}
	passengers := &fakePassengers{items: []domain.PassengerInput{
		{RouteID: routeID, Lat: -23.51, Lng: -46.61},
	}}
	uc := application.NewGenerateSimulationUseCase(repo, routes, passengers, fakeBaseline{}, fakeRouting{})
	require.NoError(t, uc.Run(context.Background(), tenantID, simID))
	require.NotNil(t, repo.result)
	assert.NotNil(t, repo.result.KmBefore)
	assert.NotNil(t, repo.result.EstimatedSavings)
	assert.NotEmpty(t, repo.result.Disclaimers)
}

type fakeApplier struct{ called bool }

func (f *fakeApplier) Apply(context.Context, domain.RouteSimulation, domain.SimulationResult) error {
	f.called = true
	return domain.ErrProductionApplyNotImplemented
}

type fakePush struct{ called bool }

func (f *fakePush) NotifyImplementation(context.Context, uuid.UUID, domain.RouteSimulation, domain.SimulationResult) error {
	f.called = true
	return nil
}

func TestImplementDueSimulationsUseCase_marksImplemented(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	simID := uuid.New()
	now := time.Now().UTC()
	sim := domain.RouteSimulation{ID: simID, TenantID: tenantID, Status: domain.StatusScheduled, CreatedBy: uuid.New()}
	repo := &scheduledRepo{
		fakeRepo: fakeRepo{
			sims: map[uuid.UUID]*domain.RouteSimulation{simID: &sim},
			result: &domain.SimulationResult{TenantID: tenantID, SimulationID: simID},
		},
		due: []domain.RouteSimulation{sim},
	}
	applier := &fakeApplier{}
	push := &fakePush{}
	uc := application.NewImplementDueSimulationsUseCase(repo, applier, push, nil)
	require.NoError(t, uc.RunOnce(context.Background(), now))
	s, err := repo.GetByID(context.Background(), tenantID, simID)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusImplemented, s.Status)
	assert.True(t, applier.called)
	assert.True(t, push.called)
}

type scheduledRepo struct {
	fakeRepo
	due []domain.RouteSimulation
}

func (r *scheduledRepo) GetScheduledDue(context.Context, time.Time) ([]domain.RouteSimulation, error) {
	return r.due, nil
}

type recordingSimAudit struct {
	events []auditdomain.Event
}

func (r *recordingSimAudit) Record(_ context.Context, ev auditdomain.Event) {
	r.events = append(r.events, ev)
}

func TestCreateSimulationUseCase_recordsAudit(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	clientID := uuid.New()
	routeID := uuid.New()
	vehicleID := uuid.New()
	repo := &fakeRepo{}
	routes := &fakeRoutes{routes: []domain.RouteInput{{
		ID: routeID, ClientID: clientID, VehicleID: vehicleID, TotalKm: 10, UpdatedAt: time.Now().UTC(),
	}}}
	audit := &recordingSimAudit{}
	uc := application.NewCreateSimulationUseCase(repo, routes, &fakePassengers{}, &fakeVehicles{cap: map[uuid.UUID]int{vehicleID: 10}}, &fakeJobs{}, audit)
	createdBy := uuid.New()
	_, err := uc.Execute(context.Background(), application.CreateSimulationInput{
		TenantID: tenantID, ClientID: clientID, Name: "Audit", SimulationType: domain.SimTypeMerge,
		InputRouteIDs: []uuid.UUID{routeID}, CreatedBy: createdBy,
	})
	require.NoError(t, err)
	require.Len(t, audit.events, 1)
	require.Equal(t, "create", audit.events[0].Action)
	require.Equal(t, "route_simulation", audit.events[0].EntityType)
}

func TestPatchSimulationUseCase_recordsAudit(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	simID := uuid.New()
	repo := &fakeRepo{sims: map[uuid.UUID]*domain.RouteSimulation{
		simID: {ID: simID, TenantID: tenantID, Status: domain.StatusGenerated},
	}}
	audit := &recordingSimAudit{}
	uc := application.NewPatchSimulationUseCase(repo, audit)
	ctx := platformmw.WithUserID(context.Background(), uuid.New())
	ctx = platformmw.WithUserRole(ctx, "tenant_admin")
	_, err := uc.Execute(ctx, application.PatchSimulationInput{
		TenantID: tenantID, SimulationID: simID, ToStatus: domain.StatusProposed,
	})
	require.NoError(t, err)
	require.Len(t, audit.events, 1)
	require.Equal(t, "update", audit.events[0].Action)
}

func TestImplementDueSimulationsUseCase_recordsAudit(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	simID := uuid.New()
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	createdBy := uuid.New()
	sim := domain.RouteSimulation{ID: simID, TenantID: tenantID, Status: domain.StatusScheduled, CreatedBy: createdBy}
	repo := &scheduledRepo{
		fakeRepo: fakeRepo{
			sims:   map[uuid.UUID]*domain.RouteSimulation{simID: &sim},
			result: &domain.SimulationResult{TenantID: tenantID, SimulationID: simID},
		},
		due: []domain.RouteSimulation{sim},
	}
	audit := &recordingSimAudit{}
	uc := application.NewImplementDueSimulationsUseCase(repo, &fakeApplier{}, &fakePush{}, audit)
	require.NoError(t, uc.RunOnce(context.Background(), now))
	require.Len(t, audit.events, 1)
	require.Equal(t, auditdomain.ActorRoleSimulationWorker, audit.events[0].ActorRole)
}
