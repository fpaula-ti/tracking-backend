package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/passenger/application"
	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

type stubRoadSnapper struct {
	result domain.RoadSnapResult
	err    error
}

func (s stubRoadSnapper) NearestOnRoad(_ context.Context, _, _ float64) (domain.RoadSnapResult, error) {
	return s.result, s.err
}

type stubSnapTenantCfg struct {
	snapMaxM int
	minStopM int
}

func (s stubSnapTenantCfg) GetMinStopDistanceM(context.Context, uuid.UUID) (int, error) {
	return s.minStopM, nil
}

func (s stubSnapTenantCfg) GetPickupPointSnapMaxM(context.Context, uuid.UUID) (int, error) {
	return s.snapMaxM, nil
}

type stubSnapPickupRepo struct {
	points []domain.PickupPoint
}

func (s *stubSnapPickupRepo) ListByRoute(_ context.Context, _, _ uuid.UUID) ([]domain.PickupPoint, error) {
	return s.points, nil
}

func (s *stubSnapPickupRepo) Create(context.Context, *domain.PickupPoint) error { panic("unused") }
func (s *stubSnapPickupRepo) GetByID(context.Context, uuid.UUID, uuid.UUID) (*domain.PickupPoint, error) {
	panic("unused")
}
func (s *stubSnapPickupRepo) Update(context.Context, *domain.PickupPoint) error { panic("unused") }
func (s *stubSnapPickupRepo) BulkUpdateSequenceOrder(context.Context, []domain.SequenceOrderUpdate) error {
	panic("unused")
}
func (s *stubSnapPickupRepo) MaxSequenceOrder(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	panic("unused")
}
func (s *stubSnapPickupRepo) Delete(context.Context, uuid.UUID, uuid.UUID) error { panic("unused") }

type stubSnapRouteReader struct{}

func (stubSnapRouteReader) GetRouteForPassengerValidation(context.Context, uuid.UUID, uuid.UUID) (uuid.UUID, uuid.UUID, error) {
	return uuid.New(), uuid.New(), nil
}

func (stubSnapRouteReader) GetRoutePickupAnchorContext(context.Context, uuid.UUID, uuid.UUID) (*domain.RoutePickupAnchorContext, error) {
	panic("unused")
}

func TestSnapPickupPointUseCase_TooFarFromRoad(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	uc := application.NewSnapPickupPointUseCase(
		stubRoadSnapper{result: domain.RoadSnapResult{Lat: -3.119, Lng: -60.021, DistanceM: 80}},
		&stubSnapPickupRepo{},
		stubSnapRouteReader{},
		stubSnapTenantCfg{snapMaxM: 50},
	)
	_, err := uc.Execute(context.Background(), application.SnapPickupPointInput{
		TenantID: tenantID, Lat: -3.12, Lng: -60.02,
	})
	require.Error(t, err)
	var noRoad *domain.PickupPointNoRoadInRadiusError
	require.ErrorAs(t, err, &noRoad)
	assert.InDelta(t, 50, noRoad.MaximumM, 1e-6)
}

func TestSnapPickupPointUseCase_NearOtherStop(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	routeID := uuid.New()
	existingID := uuid.New()
	uc := application.NewSnapPickupPointUseCase(
		stubRoadSnapper{result: domain.RoadSnapResult{Lat: -3.11901, Lng: -60.02101, DistanceM: 2}},
		&stubSnapPickupRepo{points: []domain.PickupPoint{{
			ID: existingID, TenantID: tenantID, RouteID: routeID,
			Lat: -3.119, Lng: -60.021,
		}}},
		stubSnapRouteReader{},
		stubSnapTenantCfg{snapMaxM: 50, minStopM: 100},
	)
	out, err := uc.Execute(context.Background(), application.SnapPickupPointInput{
		TenantID: tenantID, Lat: -3.12, Lng: -60.02, RouteID: &routeID,
	})
	require.NoError(t, err)
	assert.True(t, out.NearOtherStop)
}

func TestSnapPickupPointUseCase_RouteValidationFails(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	routeID := uuid.New()
	uc := application.NewSnapPickupPointUseCase(
		stubRoadSnapper{result: domain.RoadSnapResult{Lat: -3.119, Lng: -60.021, DistanceM: 2}},
		&stubSnapPickupRepo{},
		stubSnapRouteReaderFail{},
		stubSnapTenantCfg{snapMaxM: 50},
	)
	_, err := uc.Execute(context.Background(), application.SnapPickupPointInput{
		TenantID: tenantID, Lat: -3.12, Lng: -60.02, RouteID: &routeID,
	})
	require.Error(t, err)
}

type stubSnapRouteReaderFail struct{}

func (stubSnapRouteReaderFail) GetRouteForPassengerValidation(context.Context, uuid.UUID, uuid.UUID) (uuid.UUID, uuid.UUID, error) {
	return uuid.Nil, uuid.Nil, &domain.RouteNotFoundError{}
}

func (stubSnapRouteReaderFail) GetRoutePickupAnchorContext(context.Context, uuid.UUID, uuid.UUID) (*domain.RoutePickupAnchorContext, error) {
	panic("unused")
}

func TestCreatePickupPointUseCase_TooCloseToLastStop(t *testing.T) {
	tenantID := uuid.New()
	routeID := uuid.New()
	clientID := uuid.New()
	existingID := uuid.New()
	repo := &listPickupRepo{
		byRoute: map[uuid.UUID][]domain.PickupPoint{
			routeID: {{
				ID: existingID, TenantID: tenantID, RouteID: routeID,
				Lat: -23.55, Lng: -46.63, SequenceOrder: 1,
			}},
		},
		byID: map[uuid.UUID]*domain.PickupPoint{
			existingID: {ID: existingID, TenantID: tenantID, RouteID: routeID, Lat: -23.55, Lng: -46.63, SequenceOrder: 1},
		},
	}
	uc := application.NewCreatePickupPointUseCase(
		repo,
		&fakeRouteReaderWithAnchor{
			fakeRouteReader: fakeRouteReader{clientID: clientID, vehicleID: uuid.New()},
			clientLat:       -23.5, clientLng: -46.6,
		},
		fakeTenantCfg{minM: 500},
		&fakePickupCreateAssigner{repo: repo},
	)
	_, err := uc.Execute(context.Background(), application.CreatePickupPointInput{
		TenantID: tenantID, RouteID: routeID, PassengerIDs: []uuid.UUID{uuid.New()},
		ReferenceName: "Parada 2", Lat: -23.5501, Lng: -46.6301,
	})
	require.Error(t, err)
}
