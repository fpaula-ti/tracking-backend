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

func (s stubContractReader) GetCarrierMotorInfo(context.Context, uuid.UUID, uuid.UUID) (*domain.MotorContractInfo, error) {
	cp := s.info
	return &cp, nil
}

type stubRouteMotorReader struct {
	count int
}

func (s stubRouteMotorReader) CountActiveRoutesByCarrier(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return s.count, nil
}
func (s stubRouteMotorReader) ListRedistributeSlots(context.Context, uuid.UUID, uuid.UUID) ([]domain.MotorExistingRoute, error) {
	return nil, nil
}

type stubPassengerMotor struct {
	stubPassengerReader
	eligible []domain.MotorPassenger
}

func (s *stubPassengerMotor) ListMotorEligiblePassengers(context.Context, uuid.UUID, []uuid.UUID) ([]domain.MotorPassenger, error) {
	return s.eligible, nil
}

type stubRouteRepoGen struct {
	stubRouteRepo
	created []*domain.Route
	seq     int
}

func (s *stubRouteRepoGen) GetLatestRouteVehicleDriverDeadline(context.Context, uuid.UUID) (uuid.UUID, uuid.UUID, string, error) {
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
	userID := uuid.New()
	pid := uuid.New()
	vid := uuid.New()
	repo := &stubRouteRepoGen{stubRouteRepo: stubRouteRepo{route: &domain.Route{VehicleID: vid}}}
	store := &stubGenStoreMutable{}
	engine := stubGenEngine{proposals: []domain.ProposedRoute{{
		Name: "P1", VehicleID: vid, PickupStops: []domain.ProposedPickupStop{{Seq: 1, Lat: -23.5, Lng: -46.6, PassengerIDs: []uuid.UUID{pid}}},
		FactoryLat: -23.4, FactoryLng: -46.5,
	}}}
	pass := &stubPassengerMotor{eligible: []domain.MotorPassenger{{ID: pid, Lat: -23.5, Lng: -46.6}}}
	uc := application.NewGenerateRoutesUseCase(
		repo, store, engine, pass, stubTenantDestReaderConfig{}, stubCarrierReader{}, stubVehicleReaderConfig{},
		stubDriverReader{}, stubContractReader{info: domain.MotorContractInfo{Modality: "open", VehicleCapacity: 50, VehicleCategory: "bus"}},
		stubRouteMotorReader{}, &recordingBinder{},
	)
	out, err := uc.Execute(context.Background(), application.GenerateRoutesInput{
		TenantID: tenantID, UserID: userID, Mode: domain.GenerateModeCreate, CarrierID: stubTestCarrierID, PassengerIDs: []uuid.UUID{pid},
	})
	require.NoError(t, err)
	require.NotEmpty(t, repo.created)
	require.Equal(t, domain.RouteGenerationExecutionPending, out.Execution.Status)
}

func TestGenerateRoutes_RedistributeAssignExisting(t *testing.T) {
	tenantID := uuid.New()
	userID := uuid.New()
	pid := uuid.New()
	vid := uuid.New()
	rid := uuid.New()
	repo := &stubRouteRepoGen{stubRouteRepo: stubRouteRepo{route: &domain.Route{VehicleID: vid}}}
	store := &stubGenStoreMutable{stubGenStore: stubGenStore{execID: uuid.New()}}
	engine := stubGenEngine{proposals: []domain.ProposedRoute{{
		Name: "Redist", VehicleID: vid, ExistingRouteID: &rid,
		PickupStops: []domain.ProposedPickupStop{{Seq: 1, Lat: -23.5, Lng: -46.6, PassengerIDs: []uuid.UUID{pid}}},
	}}}
	pass := &stubPassengerMotor{eligible: []domain.MotorPassenger{{ID: pid, Lat: -23.5, Lng: -46.6}}}
	uc := application.NewGenerateRoutesUseCase(
		repo, store, engine, pass, stubTenantDestReaderConfig{}, stubCarrierReader{}, stubVehicleReaderConfig{},
		stubDriverReader{}, stubContractReader{info: domain.MotorContractInfo{Modality: "open", VehicleCapacity: 50, VehicleCategory: "bus"}},
		stubRouteMotorReader{count: 1}, &recordingBinder{},
	)
	_, err := uc.Execute(context.Background(), application.GenerateRoutesInput{
		TenantID: tenantID, UserID: userID, Mode: domain.GenerateModeRedistribute, CarrierID: stubTestCarrierID, PassengerIDs: []uuid.UUID{pid},
	})
	require.NoError(t, err)
}

func TestCreateRoute_DriverInactive(t *testing.T) {
	repo := &stubRouteRepoConfig{}
	uc := application.NewCreateRouteUseCase(repo, stubCarrierReader{}, stubVehicleReaderConfig{}, stubDriverReader{status: "inactive"}, stubTenantDestReaderConfig{})
	_, err := uc.Execute(context.Background(), application.CreateRouteInput{
		TenantID: uuid.New(), Name: "R", Code: "C1", CarrierID: stubTestCarrierID, VehicleID: uuid.New(), DriverID: uuid.New(),
	})
	var di *domain.DriverInactiveError
	require.ErrorAs(t, err, &di)
}

type stubPassengerReaderPublish struct {
	stubPassengerReader
	paxPerPoint map[uuid.UUID]int
}

func (s *stubPassengerReaderPublish) CountActivePassengersPerPickupPoint(context.Context, uuid.UUID, uuid.UUID) (map[uuid.UUID]int, error) {
	return s.paxPerPoint, nil
}

type stubPassengerReaderPublishCount struct {
	stubPassengerReader
	active int
}

func (s *stubPassengerReaderPublishCount) CountActivePassengersForRoute(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return s.active, nil
}
