package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/route/application"
	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

type stubGenEngine struct {
	proposals []domain.ProposedRoute
	err       error
}

func (s stubGenEngine) BuildProposals(context.Context, domain.RouteGenerationEngineInput) ([]domain.ProposedRoute, error) {
	return s.proposals, s.err
}

type stubGenStoreMutable struct {
	stubGenStore
	execs []domain.RouteGenerationExecution
}

func (s *stubGenStoreMutable) InsertExecution(_ context.Context, e *domain.RouteGenerationExecution) error {
	s.execs = append(s.execs, *e)
	return nil
}

type stubContractReader struct {
	info domain.MotorContractInfo
}

func (s stubContractReader) GetActiveContractForClient(context.Context, uuid.UUID, uuid.UUID) (*domain.MotorContractInfo, error) {
	cp := s.info
	return &cp, nil
}

type stubRouteMotorReader struct {
	count int
}

func (s stubRouteMotorReader) CountActiveRoutesByClient(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return s.count, nil
}
func (s stubRouteMotorReader) ListRedistributeSlots(context.Context, uuid.UUID, uuid.UUID) ([]domain.MotorExistingRoute, error) {
	return nil, nil
}

type stubPassengerMotor struct {
	stubPassengerReader
	eligible []domain.MotorPassenger
}

func (s *stubPassengerMotor) ListMotorEligiblePassengers(context.Context, uuid.UUID, uuid.UUID, []uuid.UUID) ([]domain.MotorPassenger, error) {
	return s.eligible, nil
}

type stubRouteRepoGen struct {
	stubRouteRepo
	created []*domain.Route
	seq     int
}

func (s *stubRouteRepoGen) GetLatestRouteVehicleDriverDeadline(context.Context, uuid.UUID, uuid.UUID) (uuid.UUID, uuid.UUID, string, error) {
	if s.route == nil {
		return uuid.Nil, uuid.Nil, "", &domain.NoTemplateRouteError{}
	}
	return uuid.New(), uuid.New(), "08:00", nil
}
func (s *stubRouteRepoGen) NextInternalCodeSequence(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	s.seq++
	return s.seq, nil
}
func (s *stubRouteRepoGen) Create(_ context.Context, r *domain.Route) error {
	s.created = append(s.created, r)
	return nil
}

func TestGenerateRoutes_Create_HappyPath(t *testing.T) {
	tenantID := uuid.New()
	clientID := uuid.New()
	userID := uuid.New()
	pid := uuid.New()
	vid := uuid.New()
	repo := &stubRouteRepoGen{stubRouteRepo: stubRouteRepo{route: &domain.Route{VehicleID: vid, ClientID: clientID}}}
	store := &stubGenStoreMutable{}
	engine := stubGenEngine{proposals: []domain.ProposedRoute{{
		Name: "P1", VehicleID: vid, PickupStops: []domain.ProposedPickupStop{{Seq: 1, Lat: -23.5, Lng: -46.6, PassengerIDs: []uuid.UUID{pid}}},
		FactoryLat: -23.4, FactoryLng: -46.5,
	}}}
	pass := &stubPassengerMotor{eligible: []domain.MotorPassenger{{ID: pid, Lat: -23.5, Lng: -46.6}}}
	uc := application.NewGenerateRoutesUseCase(
		repo, store, engine, pass, stubClientReaderConfig{}, stubVehicleReaderConfig{},
		stubDriverReader{}, stubContractReader{info: domain.MotorContractInfo{Modality: "open", VehicleCapacity: 50, VehicleCategory: "bus"}},
		stubRouteMotorReader{}, &recordingBinder{},
	)
	out, err := uc.Execute(context.Background(), application.GenerateRoutesInput{
		TenantID: tenantID, UserID: userID, ClientID: clientID, Mode: domain.GenerateModeCreate, PassengerIDs: []uuid.UUID{pid},
	})
	require.NoError(t, err)
	require.NotEmpty(t, repo.created)
	require.Equal(t, domain.RouteGenerationExecutionPending, out.Execution.Status)
}

func TestGenerateRoutes_RedistributeAssignExisting(t *testing.T) {
	tenantID := uuid.New()
	clientID := uuid.New()
	userID := uuid.New()
	pid := uuid.New()
	vid := uuid.New()
	rid := uuid.New()
	repo := &stubRouteRepoGen{stubRouteRepo: stubRouteRepo{route: &domain.Route{VehicleID: vid, ClientID: clientID}}}
	store := &stubGenStoreMutable{stubGenStore: stubGenStore{execID: uuid.New()}}
	engine := stubGenEngine{proposals: []domain.ProposedRoute{{
		Name: "Redist", VehicleID: vid, ExistingRouteID: &rid,
		PickupStops: []domain.ProposedPickupStop{{Seq: 1, Lat: -23.5, Lng: -46.6, PassengerIDs: []uuid.UUID{pid}}},
	}}}
	pass := &stubPassengerMotor{eligible: []domain.MotorPassenger{{ID: pid, Lat: -23.5, Lng: -46.6}}}
	uc := application.NewGenerateRoutesUseCase(
		repo, store, engine, pass, stubClientReaderConfig{}, stubVehicleReaderConfig{},
		stubDriverReader{}, stubContractReader{info: domain.MotorContractInfo{Modality: "open", VehicleCapacity: 50, VehicleCategory: "bus"}},
		stubRouteMotorReader{count: 2},
		&recordingBinder{},
	)
	_, err := uc.Execute(context.Background(), application.GenerateRoutesInput{
		TenantID: tenantID, UserID: userID, ClientID: clientID, Mode: domain.GenerateModeRedistribute, PassengerIDs: []uuid.UUID{pid},
	})
	require.NoError(t, err)
}

func TestValidateRouteAssignments_DriverInactive(t *testing.T) {
	repo := &stubRouteRepoConfig{}
	uc := application.NewCreateRouteUseCase(repo, stubVehicleReaderConfig{}, stubDriverReader{status: "inactive"}, stubClientReaderConfig{})
	_, err := uc.Execute(context.Background(), application.CreateRouteInput{
		TenantID: uuid.New(), Name: "R", Code: "C", ClientID: uuid.New(), VehicleID: uuid.New(), DriverID: uuid.New(),
	})
	var di *domain.DriverInactiveError
	require.ErrorAs(t, err, &di)
}

func TestPublishRoute_DurationExceeds(t *testing.T) {
	poly := "abc"
	dur := 500
	ppID := uuid.New()
	rt := &domain.Route{
		ID: uuid.New(), TenantID: uuid.New(), ClientID: uuid.New(), VehicleID: uuid.New(),
		Status: domain.RouteStatusDraft, EncodedPolyline: &poly, EstimatedTravelDurationMin: &dur,
	}
	stops := []domain.RoutePickupStop{{ID: ppID, Lat: -23.55, Lng: -46.63}, {ID: uuid.New(), Lat: -23.551, Lng: -46.631}}
	pass := &stubPassengerReaderPublish{paxPerPoint: map[uuid.UUID]int{ppID: 1, stops[1].ID: 0}}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{minStopM: 5000}, stubVehicleReader{}, pass, &stubPickupReader{stops: stops})
	uc := application.NewPublishRouteUseCase(&stubRouteRepo{route: rt}, stubTenantCfg{minStopM: 5000}, stubVehicleReader{}, stubClientReaderConfig{}, pass, &stubPickupReader{stops: stops}, detail, nil)
	_, err := uc.Execute(context.Background(), rt.TenantID, rt.ID)
	var de *domain.DurationExceedsLimitError
	require.ErrorAs(t, err, &de)
}

func TestPublishRoute_DurationOverrideApproved(t *testing.T) {
	poly := "abc"
	dur := 500
	ppID := uuid.New()
	rt := &domain.Route{
		ID: uuid.New(), TenantID: uuid.New(), ClientID: uuid.New(), VehicleID: uuid.New(),
		Status: domain.RouteStatusDraft, EncodedPolyline: &poly, EstimatedTravelDurationMin: &dur,
		DurationOverrideApproved: true,
	}
	stops := []domain.RoutePickupStop{{ID: ppID, Lat: -23.55, Lng: -46.63}}
	pass := &stubPassengerReaderPublish{paxPerPoint: map[uuid.UUID]int{ppID: 2}}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, pass, &stubPickupReader{stops: stops})
	uc := application.NewPublishRouteUseCase(&stubRouteRepo{route: rt}, stubTenantCfg{}, stubVehicleReader{}, stubClientReaderConfig{}, pass, &stubPickupReader{stops: stops}, detail, nil)
	out, err := uc.Execute(context.Background(), rt.TenantID, rt.ID)
	require.NoError(t, err)
	require.Equal(t, domain.RouteStatusPublished, out.Detail.Route.Status)
}

func TestPublishRoute_CapacityExceeded(t *testing.T) {
	poly := "abc"
	dur := 10
	ppID := uuid.New()
	rt := &domain.Route{
		ID: uuid.New(), TenantID: uuid.New(), ClientID: uuid.New(), VehicleID: uuid.New(),
		Status: domain.RouteStatusDraft, EncodedPolyline: &poly, EstimatedTravelDurationMin: &dur,
	}
	stops := []domain.RoutePickupStop{{ID: ppID, Lat: -23.55, Lng: -46.63}}
	passCount := &stubPassengerReaderPublishCount{stubPassengerReaderPublish: stubPassengerReaderPublish{paxPerPoint: map[uuid.UUID]int{ppID: 2}}, active: 50}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReaderConfig{capacity: 1}, passCount, &stubPickupReader{stops: stops})
	uc := application.NewPublishRouteUseCase(&stubRouteRepo{route: rt}, stubTenantCfg{}, stubVehicleReaderConfig{capacity: 1}, stubClientReaderConfig{}, passCount, &stubPickupReader{stops: stops}, detail, nil)
	_, err := uc.Execute(context.Background(), rt.TenantID, rt.ID)
	var ce *domain.CapacityExceededError
	require.ErrorAs(t, err, &ce)
}

type stubPassengerReaderPublishCount struct {
	stubPassengerReaderPublish
	active int
}

func (s *stubPassengerReaderPublishCount) CountActivePassengersForRoute(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return s.active, nil
}

func TestPublishRoute_WithGeometry(t *testing.T) {
	poly := "abc"
	dur := 30
	ppID := uuid.New()
	rt := &domain.Route{
		ID: uuid.New(), TenantID: uuid.New(), ClientID: uuid.New(), VehicleID: uuid.New(),
		Status: domain.RouteStatusDraft, EncodedPolyline: &poly, EstimatedTravelDurationMin: &dur,
	}
	stops := []domain.RoutePickupStop{{ID: ppID, Lat: -23.55, Lng: -46.63}}
	pass := &stubPassengerReaderPublish{paxPerPoint: map[uuid.UUID]int{ppID: 2}}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{minStopM: 200}, stubVehicleReader{}, pass, &stubPickupReader{stops: stops})
	uc := application.NewPublishRouteUseCase(&stubRouteRepo{route: rt}, stubTenantCfg{minStopM: 200}, stubVehicleReader{}, stubClientReaderConfig{}, pass, &stubPickupReader{stops: stops}, detail, nil)
	out, err := uc.Execute(context.Background(), rt.TenantID, rt.ID)
	require.NoError(t, err)
	require.Equal(t, domain.RouteStatusPublished, out.Detail.Route.Status)
}

type stubPassengerReaderPublish struct {
	stubPassengerReader
	paxPerPoint map[uuid.UUID]int
}

func (s *stubPassengerReaderPublish) CountActivePassengersPerPickupPoint(context.Context, uuid.UUID, uuid.UUID) (map[uuid.UUID]int, error) {
	return s.paxPerPoint, nil
}
