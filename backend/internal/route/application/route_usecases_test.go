package application_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/route/application"
	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

type stubRouteRepo struct {
	route *domain.Route
}

func (s *stubRouteRepo) cloneRoute() *domain.Route {
	if s.route == nil {
		return nil
	}
	cp := *s.route
	return &cp
}

func (s *stubRouteRepo) ValidateRouteAssignments(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return nil
}
func (s *stubRouteRepo) Create(context.Context, *domain.Route) error { return nil }
func (s *stubRouteRepo) GetByID(context.Context, uuid.UUID, uuid.UUID) (*domain.Route, error) {
	return s.cloneRoute(), nil
}
func (s *stubRouteRepo) List(context.Context, domain.RouteFilter) ([]domain.Route, int, error) {
	return nil, 0, nil
}
func (s *stubRouteRepo) Update(_ context.Context, r *domain.Route) error {
	if s.route != nil && r != nil {
		*s.route = *r
	}
	return nil
}
func (s *stubRouteRepo) UpdateStatus(_ context.Context, _, _ uuid.UUID, st domain.RouteStatus) error {
	if s.route != nil {
		s.route.Status = st
	}
	return nil
}
func (s *stubRouteRepo) HasActiveExecutions(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return false, nil
}
func (s *stubRouteRepo) UpdateGeometry(context.Context, uuid.UUID, uuid.UUID, string, float64, int, bool) error {
	return nil
}
func (s *stubRouteRepo) ApproveDurationOverride(_ context.Context, _, _ uuid.UUID, _ uuid.UUID) error {
	if s.route != nil {
		s.route.DurationOverrideApproved = true
	}
	return nil
}
func (s *stubRouteRepo) Publish(context.Context, uuid.UUID, uuid.UUID, json.RawMessage) error {
	if s.route != nil {
		s.route.Status = domain.RouteStatusPublished
		s.route.PublishedVersion = 1
	}
	return nil
}
func (s *stubRouteRepo) SetOperationalStatus(_ context.Context, _, _ uuid.UUID, st domain.OperationalStatus) error {
	if s.route != nil {
		s.route.OperationalStatus = st
	}
	return nil
}
func (s *stubRouteRepo) ListRoutesPendingInactive(context.Context, int) ([]domain.PendingRoute, error) {
	return nil, nil
}
func (s *stubRouteRepo) NextInternalCodeSequence(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 1, nil
}
func (s *stubRouteRepo) SetApprovalStatus(_ context.Context, _, _ uuid.UUID, st domain.ApprovalStatus) error {
	if s.route != nil {
		s.route.ApprovalStatus = st
	}
	return nil
}
func (s *stubRouteRepo) HardDeleteProposalRoute(context.Context, uuid.UUID, uuid.UUID) error { return nil }
func (s *stubRouteRepo) GetLatestRouteVehicleDriverDeadline(context.Context, uuid.UUID) (uuid.UUID, uuid.UUID, string, error) {
	return uuid.Nil, uuid.Nil, "", nil
}

type stubPickupReader struct {
	stops []domain.RoutePickupStop
}

func (s *stubPickupReader) ListActiveOrderedByRoute(context.Context, uuid.UUID, uuid.UUID) ([]domain.RoutePickupStop, error) {
	return s.stops, nil
}
func (s *stubPickupReader) CountPickupPointsByRoute(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return len(s.stops), nil
}

type stubTenantDestReader struct{}

func (stubTenantDestReader) GetDestination(context.Context, uuid.UUID) (float64, float64, string, error) {
	return -23.5, -46.6, "active", nil
}
func (stubTenantDestReader) GetSlugAndStatus(context.Context, uuid.UUID) (string, string, error) {
	return "slug", "active", nil
}

type stubTenantCfg struct {
	minStopM int
}

func (s stubTenantCfg) GetConfig(context.Context, uuid.UUID) (*domain.TenantConfigValues, error) {
	minM := s.minStopM
	if minM == 0 {
		minM = 200
	}
	return &domain.TenantConfigValues{MaxRouteDurationMin: 120, MinStopDistanceM: minM}, nil
}

type stubRoutingEngine struct {
	res domain.RouteGeometryResult
}

func (s stubRoutingEngine) Route(context.Context, []domain.LatLng) (domain.RouteGeometryResult, error) {
	return s.res, nil
}

type stubVehicleReader struct{}

func (stubVehicleReader) GetVehicleCapacityAndStatus(context.Context, uuid.UUID, uuid.UUID) (int, string, error) {
	return 40, "active", nil
}
func (stubVehicleReader) GetVehicleCapacityCategoryAndStatus(context.Context, uuid.UUID, uuid.UUID) (int, string, string, error) {
	return 40, "bus", "active", nil
}
func (stubVehicleReader) GetVehicleCarrierID(context.Context, uuid.UUID, uuid.UUID) (uuid.UUID, error) {
	return uuid.MustParse("11111111-1111-1111-1111-111111111111"), nil
}

type stubPassengerReader struct{}

func (stubPassengerReader) CountActivePassengersForRoute(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 0, nil
}
func (stubPassengerReader) CountActivePassengersForRoutes(context.Context, uuid.UUID, []uuid.UUID) (map[uuid.UUID]int, error) {
	return map[uuid.UUID]int{}, nil
}
func (stubPassengerReader) CountActivePassengersPerPickupPoint(context.Context, uuid.UUID, uuid.UUID) (map[uuid.UUID]int, error) {
	return map[uuid.UUID]int{}, nil
}
func (stubPassengerReader) CountActiveBagPassengersByTenant(context.Context, uuid.UUID) (int, error) {
	return 0, nil
}
func (stubPassengerReader) ListActiveBagPassengerIDsByTenant(context.Context, uuid.UUID) ([]uuid.UUID, error) {
	return nil, nil
}
func (stubPassengerReader) ListMotorEligiblePassengers(context.Context, uuid.UUID, []uuid.UUID) ([]domain.MotorPassenger, error) {
	return nil, nil
}

func TestCalculateGeometry_HappyPath(t *testing.T) {
	tenantID := uuid.New()
	routeID := uuid.New()
	rt := &domain.Route{ID: routeID, TenantID: tenantID, Status: domain.RouteStatusDraft}
	stops := []domain.RoutePickupStop{{Lat: -23.55, Lng: -46.63}}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{stops: stops})
	uc := application.NewCalculateGeometryUseCase(
		&stubRouteRepo{route: rt},
		&stubPickupReader{stops: stops},
		stubTenantDestReader{},
		stubTenantCfg{},
		stubRoutingEngine{res: domain.RouteGeometryResult{
			EncodedPolyline: "abc", DistanceKm: 10, DurationMin: 30, Engine: domain.RoutingEngineOSRM,
		}},
		detail,
	)
	out, err := uc.Execute(context.Background(), tenantID, routeID)
	require.NoError(t, err)
	require.NotNil(t, out.RoutingEngine)
}

func TestCalculateGeometry_NoPickupPoints(t *testing.T) {
	tenantID := uuid.New()
	routeID := uuid.New()
	rt := &domain.Route{ID: routeID, TenantID: tenantID, Status: domain.RouteStatusDraft}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{})
	uc := application.NewCalculateGeometryUseCase(
		&stubRouteRepo{route: rt},
		&stubPickupReader{},
		stubTenantDestReader{},
		stubTenantCfg{},
		stubRoutingEngine{},
		detail,
	)
	_, err := uc.Execute(context.Background(), tenantID, routeID)
	var npp *domain.NoActivePickupPointsError
	require.ErrorAs(t, err, &npp)
}

func TestCalculateGeometry_ArchivedRoute(t *testing.T) {
	tenantID := uuid.New()
	routeID := uuid.New()
	rt := &domain.Route{ID: routeID, TenantID: tenantID, Status: domain.RouteStatusArchived}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{})
	uc := application.NewCalculateGeometryUseCase(
		&stubRouteRepo{route: rt},
		&stubPickupReader{},
		stubTenantDestReader{},
		stubTenantCfg{},
		stubRoutingEngine{},
		detail,
	)
	_, err := uc.Execute(context.Background(), tenantID, routeID)
	var rim *domain.RouteImmutableError
	require.ErrorAs(t, err, &rim)
}

func TestCalculateGeometry_ClientInactive(t *testing.T) {
	tenantID := uuid.New()
	routeID := uuid.New()
	rt := &domain.Route{ID: routeID, TenantID: tenantID, Status: domain.RouteStatusDraft}
	stops := []domain.RoutePickupStop{{Lat: -23.55, Lng: -46.63}}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{stops: stops})
	uc := application.NewCalculateGeometryUseCase(
		&stubRouteRepo{route: rt},
		&stubPickupReader{stops: stops},
		stubTenantDestReaderConfig{status: "inactive"},
		stubTenantCfg{},
		stubRoutingEngine{},
		detail,
	)
	_, err := uc.Execute(context.Background(), tenantID, routeID)
	var ci *domain.TenantSuspendedError
	require.ErrorAs(t, err, &ci)
}

func TestCalculateGeometry_RoutingEngineUnavailable(t *testing.T) {
	tenantID := uuid.New()
	routeID := uuid.New()
	rt := &domain.Route{ID: routeID, TenantID: tenantID, Status: domain.RouteStatusDraft}
	stops := []domain.RoutePickupStop{{Lat: -23.55, Lng: -46.63}}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{stops: stops})
	uc := application.NewCalculateGeometryUseCase(
		&stubRouteRepo{route: rt},
		&stubPickupReader{stops: stops},
		stubTenantDestReader{},
		stubTenantCfg{},
		failingRoutingEngine{},
		detail,
	)
	_, err := uc.Execute(context.Background(), tenantID, routeID)
	var rue *domain.RoutingEngineUnavailableError
	require.ErrorAs(t, err, &rue)
}

type failingRoutingEngine struct{}

func (failingRoutingEngine) Route(context.Context, []domain.LatLng) (domain.RouteGeometryResult, error) {
	return domain.RouteGeometryResult{}, errors.New("engine down")
}

func TestAssignPassengers_NoSelection(t *testing.T) {
	uc := application.NewAssignPassengersUseCase(&stubRouteRepo{}, stubPassengerReader{}, stubVehicleReader{}, nil)
	err := uc.Execute(context.Background(), application.AssignPassengersInput{TenantID: uuid.New(), RouteID: uuid.New()})
	var nps *domain.NoPassengersSelectedError
	require.ErrorAs(t, err, &nps)
}

func TestGenerateRoutes_InvalidMode(t *testing.T) {
	uc := application.NewGenerateRoutesUseCase(nil, nil, nil, nil, nil, stubCarrierReader{}, nil, nil, nil, nil, nil)
	_, err := uc.Execute(context.Background(), application.GenerateRoutesInput{
		TenantID: uuid.New(), UserID: uuid.New(),
		Mode: "invalid", PassengerIDs: []uuid.UUID{uuid.New()},
	})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
}

func TestGenerateRoutes_NoPassengersSelected(t *testing.T) {
	uc := application.NewGenerateRoutesUseCase(nil, nil, nil, nil, nil, stubCarrierReader{}, nil, nil, nil, nil, nil)
	_, err := uc.Execute(context.Background(), application.GenerateRoutesInput{
		TenantID: uuid.New(), UserID: uuid.New(), CarrierID: stubTestCarrierID,
		Mode: domain.GenerateModeCreate,
	})
	var nps *domain.NoPassengersSelectedError
	require.ErrorAs(t, err, &nps)
}

func TestGroupMotorPassengers_Merge50m(t *testing.T) {
	t.Parallel()
	// exercise assign grouping via exported behavior through AssignPassengers with stub binder
	binder := &recordingBinder{}
	repo := &stubRouteRepo{route: &domain.Route{
		ID: uuid.New(), TenantID: uuid.New(), VehicleID: uuid.New(),
	}}
	pass := &stubPassengerReaderWithEligible{
		eligible: []domain.MotorPassenger{
			{ID: uuid.New(), Lat: -23.55, Lng: -46.63},
			{ID: uuid.New(), Lat: -23.55001, Lng: -46.63001},
		},
	}
	uc := application.NewAssignPassengersUseCase(repo, pass, stubVehicleReader{}, binder)
	err := uc.Execute(context.Background(), application.AssignPassengersInput{
		TenantID: repo.route.TenantID, RouteID: repo.route.ID,
		PassengerIDs: []uuid.UUID{pass.eligible[0].ID, pass.eligible[1].ID},
	})
	require.NoError(t, err)
	require.Len(t, binder.stops, 1)
}

type stubPassengerReaderWithEligible struct {
	stubPassengerReader
	eligible []domain.MotorPassenger
}

func (s *stubPassengerReaderWithEligible) ListMotorEligiblePassengers(context.Context, uuid.UUID, []uuid.UUID) ([]domain.MotorPassenger, error) {
	return s.eligible, nil
}

type recordingBinder struct {
	stops []domain.ProposedPickupStop
}

func (r *recordingBinder) AssignPassengersToRoute(_ context.Context, _ uuid.UUID, _ uuid.UUID, stops []domain.ProposedPickupStop) error {
	r.stops = stops
	return nil
}
func (r *recordingBinder) CreatePickupAndAssignBagPassengers(context.Context, uuid.UUID, uuid.UUID, int, float64, float64, []uuid.UUID) (uuid.UUID, error) {
	return uuid.Nil, nil
}
func (r *recordingBinder) CreateFactoryStop(context.Context, uuid.UUID, uuid.UUID, int, float64, float64) error {
	return nil
}
func (r *recordingBinder) UnassignPassengersForRoute(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}
