package infrastructure

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	routedomain "github.com/FlavioVilaca/tracking/internal/route/domain"
	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

type fakeRoutingEngine struct{}

func (fakeRoutingEngine) Route(_ context.Context, points []routedomain.LatLng) (routedomain.RouteGeometryResult, error) {
	return routedomain.RouteGeometryResult{
		EncodedPolyline: "abc",
		DistanceKm:      12.5,
		DurationMin:     30,
		Engine:          routedomain.RoutingEngineOSRM,
	}, nil
}

func TestMemoryObjectStorage_putAndPresign(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := NewMemoryObjectStorage()
	require.NoError(t, s.Put(ctx, "k1", []byte("pdf"), "application/pdf"))
	url, err := s.PresignGet(ctx, "k1", 15*time.Minute)
	require.NoError(t, err)
	require.Contains(t, url, "memory://k1")
}

func TestProposalPDFRenderer_rendersBothVariants(t *testing.T) {
	t.Parallel()
	r := NewProposalPDFRenderer()
	sim := domain.RouteSimulation{Name: "Test", SimulationType: domain.SimTypeMerge}
	kmBefore, kmAfter, savings, conf := 10.0, 8.0, 5.0, 20.0
	res := domain.SimulationResult{
		KmBefore: &kmBefore, KmAfter: &kmAfter, EstimatedSavings: &savings, ConfidenceIntervalPct: &conf,
		ProposedRoutes: domain.ProposedRoutes{Routes: []domain.ProposedRoute{{Km: 8, Stops: []domain.ProposedRouteStop{{SequenceOrder: 1}}}}},
		Disclaimers:    domain.DefaultDisclaimers(),
	}
	internal, err := r.RenderInternal(context.Background(), sim, res)
	require.NoError(t, err)
	require.NotEmpty(t, internal)
	factory, err := r.RenderFactory(context.Background(), sim, res)
	require.NoError(t, err)
	require.NotEmpty(t, factory)
}

func TestRoutingEngineAdapter_delegates(t *testing.T) {
	t.Parallel()
	a := NewRoutingEngineAdapter(fakeRoutingEngine{})
	poly, km, dur, err := a.RouteGeometry(context.Background(), []domain.LatLng{{Lat: 1, Lng: 2}, {Lat: 3, Lng: 4}})
	require.NoError(t, err)
	require.Equal(t, "abc", poly)
	require.InDelta(t, 12.5, km, 0.01)
	require.InDelta(t, 30.0, dur, 0.01)
}

func TestProductionApplierStub_returnsNotImplemented(t *testing.T) {
	t.Parallel()
	err := ProductionApplierStub{}.Apply(context.Background(), domain.RouteSimulation{}, domain.SimulationResult{})
	require.ErrorIs(t, err, domain.ErrProductionApplyNotImplemented)
}

func TestJobPublisherAdapter_nilSafe(t *testing.T) {
	t.Parallel()
	var a *JobPublisherAdapter
	require.NoError(t, a.EnqueueGeneration(context.Background(), uuid.New(), uuid.New()))
}

func TestReaders_nilPoolErrors(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	_, err := (*PassengerReaderPostgres)(nil).GetActivePassengersByRoute(ctx, uuid.New(), []uuid.UUID{uuid.New()})
	require.Error(t, err)
	_, err = (*VehicleReaderPostgres)(nil).GetCapacities(ctx, uuid.New(), []uuid.UUID{uuid.New()})
	require.Error(t, err)
	_, _, err = (*FinancialBaselineReaderPostgres)(nil).LatestCostPerKm(ctx, uuid.New(), uuid.New())
	require.Error(t, err)
	_, err = (*RouteReaderPostgres)(nil).GetRoutesForSimulation(ctx, uuid.New(), uuid.New(), nil)
	require.Error(t, err)
}

func TestSimulationRepository_nilPool(t *testing.T) {
	t.Parallel()
	repo := NewSimulationRepository(nil)
	sim := &domain.RouteSimulation{}
	err := repo.Create(context.Background(), sim)
	require.Error(t, err)
}
