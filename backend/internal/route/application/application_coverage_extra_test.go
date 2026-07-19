package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/route/application"
	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

type stubDriverReader struct {
	status string
	err    error
}

func (s stubDriverReader) GetDriverStatus(context.Context, uuid.UUID, uuid.UUID) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	if s.status == "" {
		return "active", nil
	}
	return s.status, nil
}

type stubTenantDestReaderConfig struct {
	slug   string
	status string
	lat    float64
	lng    float64
	err    error
}

func (s stubTenantDestReaderConfig) GetDestination(context.Context, uuid.UUID) (float64, float64, string, error) {
	if s.err != nil {
		return 0, 0, "", s.err
	}
	st := s.status
	if st == "" {
		st = "active"
	}
	return s.lat, s.lng, st, nil
}
func (s stubTenantDestReaderConfig) GetSlugAndStatus(context.Context, uuid.UUID) (string, string, error) {
	if s.err != nil {
		return "", "", s.err
	}
	slug := s.slug
	if slug == "" {
		slug = "client"
	}
	st := s.status
	if st == "" {
		st = "active"
	}
	return slug, st, nil
}

type stubVehicleReaderConfig struct {
	capacity  int
	status    string
	category  string
	carrierID uuid.UUID
	err       error
}

func (s stubVehicleReaderConfig) GetVehicleCapacityAndStatus(context.Context, uuid.UUID, uuid.UUID) (int, string, error) {
	if s.err != nil {
		return 0, "", s.err
	}
	st := s.status
	if st == "" {
		st = "active"
	}
	cap := s.capacity
	if cap == 0 {
		cap = 40
	}
	return cap, st, nil
}
func (s stubVehicleReaderConfig) GetVehicleCapacityCategoryAndStatus(context.Context, uuid.UUID, uuid.UUID) (int, string, string, error) {
	cap, st, err := s.GetVehicleCapacityAndStatus(context.Background(), uuid.Nil, uuid.Nil)
	cat := s.category
	if cat == "" {
		cat = "bus"
	}
	return cap, cat, st, err
}
func (s stubVehicleReaderConfig) GetVehicleCarrierID(context.Context, uuid.UUID, uuid.UUID) (uuid.UUID, error) {
	if s.err != nil {
		return uuid.Nil, s.err
	}
	if s.carrierID != uuid.Nil {
		return s.carrierID, nil
	}
	return stubTestCarrierID, nil
}

type stubCarrierReader struct {
	name   string
	status string
	err    error
}

var stubTestCarrierID = uuid.MustParse("11111111-1111-1111-1111-111111111111")

func (s stubCarrierReader) GetCarrierNameAndStatus(context.Context, uuid.UUID, uuid.UUID) (string, string, error) {
	if s.err != nil {
		return "", "", s.err
	}
	name := s.name
	if name == "" {
		name = "Carrier Test"
	}
	st := s.status
	if st == "" {
		st = "active"
	}
	return name, st, nil
}
func (s stubCarrierReader) GetCarrierContractRoutesCount(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 10, nil
}

type stubRouteRepoConfig struct {
	stubRouteRepo
	routes     []domain.Route
	total      int
	createErr  error
	validateErr error
}

func (s *stubRouteRepoConfig) ValidateRouteAssignments(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return s.validateErr
}
func (s *stubRouteRepoConfig) List(context.Context, domain.RouteFilter) ([]domain.Route, int, error) {
	return s.routes, s.total, nil
}
func (s *stubRouteRepoConfig) Create(context.Context, *domain.Route) error {
	if s.createErr != nil {
		return s.createErr
	}
	return nil
}

type stubGenStore struct {
	execID uuid.UUID
	pending int
}

func (s *stubGenStore) InsertExecution(context.Context, *domain.RouteGenerationExecution) error { return nil }
func (s *stubGenStore) InsertLink(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error    { return nil }
func (s *stubGenStore) ListExecutions(context.Context, uuid.UUID, *domain.RouteGenerationExecutionStatus, int, int) ([]domain.RouteGenerationExecution, int, error) {
	return nil, 0, nil
}
func (s *stubGenStore) GetExecution(context.Context, uuid.UUID, uuid.UUID) (*domain.RouteGenerationExecution, error) {
	return &domain.RouteGenerationExecution{ID: uuid.New(), Status: domain.RouteGenerationExecutionPending}, nil
}
func (s *stubGenStore) ListLinksByExecution(context.Context, uuid.UUID, uuid.UUID) ([]domain.RouteGenerationRouteLink, error) {
	return []domain.RouteGenerationRouteLink{{RouteID: uuid.New(), LinkStatus: domain.RouteGenerationLinkPending}}, nil
}
func (s *stubGenStore) UpdateLinkStatus(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, domain.RouteGenerationLinkStatus) error {
	return nil
}
func (s *stubGenStore) SetExecutionStatus(context.Context, uuid.UUID, uuid.UUID, domain.RouteGenerationExecutionStatus) error {
	return nil
}
func (s *stubGenStore) CountPendingLinks(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return s.pending, nil
}
func (s *stubGenStore) PendingExecutionForRoute(context.Context, uuid.UUID, uuid.UUID) (uuid.UUID, error) {
	return s.execID, nil
}

func TestCreateRoute_ValidationErrors(t *testing.T) {
	repo := &stubRouteRepoConfig{}
	uc := application.NewCreateRouteUseCase(repo, stubCarrierReader{}, stubVehicleReaderConfig{}, stubDriverReader{}, stubTenantDestReaderConfig{})
	_, err := uc.Execute(context.Background(), application.CreateRouteInput{TenantID: uuid.New(), Name: "  "})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)

	_, err = uc.Execute(context.Background(), application.CreateRouteInput{TenantID: uuid.New(), Name: "R", Code: " "})
	var rc *domain.RouteCodeRequiredError
	require.ErrorAs(t, err, &rc)
}

func TestCreateRoute_VehicleUnavailable(t *testing.T) {
	repo := &stubRouteRepoConfig{}
	uc := application.NewCreateRouteUseCase(repo, stubCarrierReader{}, stubVehicleReaderConfig{status: "maintenance"}, stubDriverReader{}, stubTenantDestReaderConfig{})
	_, err := uc.Execute(context.Background(), application.CreateRouteInput{
		TenantID: uuid.New(), Name: "R", Code: "C1", CarrierID: stubTestCarrierID, VehicleID: uuid.New(), DriverID: uuid.New(),
	})
	var vu *domain.VehicleUnavailableError
	require.ErrorAs(t, err, &vu)
}

func TestCreateRoute_HappyPath(t *testing.T) {
	repo := &stubRouteRepoConfig{}
	uc := application.NewCreateRouteUseCase(repo, stubCarrierReader{}, stubVehicleReaderConfig{}, stubDriverReader{}, stubTenantDestReaderConfig{slug: "acme"})
	out, err := uc.Execute(context.Background(), application.CreateRouteInput{
		TenantID: uuid.New(), Name: "Rota", Code: "RT-1", CarrierID: stubTestCarrierID, VehicleID: uuid.New(), DriverID: uuid.New(), ArrivalDeadline: "08:00",
	})
	require.NoError(t, err)
	require.NotEmpty(t, out.InternalCode)
}

func TestListRoutes_Empty(t *testing.T) {
	repo := &stubRouteRepoConfig{}
	uc := application.NewListRoutesUseCase(repo, stubPassengerReader{})
	out, err := uc.Execute(context.Background(), application.ListRoutesInput{TenantID: uuid.New()})
	require.NoError(t, err)
	require.Empty(t, out.Routes)
}

func TestListRoutes_WithCounts(t *testing.T) {
	rid := uuid.New()
	repo := &stubRouteRepoConfig{routes: []domain.Route{{ID: rid}}, total: 1}
	pass := &stubPassengerReaderWithCounts{counts: map[uuid.UUID]int{rid: 3}}
	uc := application.NewListRoutesUseCase(repo, pass)
	out, err := uc.Execute(context.Background(), application.ListRoutesInput{TenantID: uuid.New()})
	require.NoError(t, err)
	require.Equal(t, 3, out.PassengerCounts[rid])
}

type stubPassengerReaderWithCounts struct {
	stubPassengerReader
	counts map[uuid.UUID]int
}

func (s *stubPassengerReaderWithCounts) CountActivePassengersForRoutes(context.Context, uuid.UUID, []uuid.UUID) (map[uuid.UUID]int, error) {
	return s.counts, nil
}

func TestGetRoute_HappyPath(t *testing.T) {
	rid := uuid.New()
	rt := &domain.Route{ID: rid, TenantID: uuid.New(), VehicleID: uuid.New(), Status: domain.RouteStatusDraft}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{})
	uc := application.NewGetRouteUseCase(&stubRouteRepo{route: rt}, detail)
	out, err := uc.Execute(context.Background(), rt.TenantID, rid)
	require.NoError(t, err)
	require.Equal(t, rid, out.Route.ID)
}

func TestApproveRouteProposal_InvalidState(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), Status: domain.RouteStatusPublished, ApprovalStatus: domain.ApprovalApproved}
	uc := application.NewApproveRouteProposalUseCase(&stubRouteRepo{route: rt}, &stubGenStore{})
	_, err := uc.Execute(context.Background(), rt.TenantID, rt.ID)
	var rps *domain.RouteProposalStateError
	require.ErrorAs(t, err, &rps)
}

func TestApproveRouteProposal_HappyPath(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), Status: domain.RouteStatusDraft, ApprovalStatus: domain.ApprovalAwaitingApproval}
	store := &stubGenStore{execID: uuid.New(), pending: 1}
	uc := application.NewApproveRouteProposalUseCase(&stubRouteRepo{route: rt}, store)
	out, err := uc.Execute(context.Background(), rt.TenantID, rt.ID)
	require.NoError(t, err)
	require.NotNil(t, out)
}

func TestRejectRouteProposal_InvalidState(t *testing.T) {
	rt := &domain.Route{Status: domain.RouteStatusPublished, ApprovalStatus: domain.ApprovalApproved}
	uc := application.NewRejectRouteProposalUseCase(&stubRouteRepo{route: rt}, &stubGenStore{})
	err := uc.Execute(context.Background(), uuid.New(), rt.ID)
	var rps *domain.RouteProposalStateError
	require.ErrorAs(t, err, &rps)
}

func TestMarkOperationalStatus_DisallowedTransition(t *testing.T) {
	uc := application.NewMarkRouteOperationalStatusUseCase(&stubRouteRepo{route: &domain.Route{OperationalStatus: domain.OperationalActive}})
	err := uc.Execute(context.Background(), application.MarkOperationalInput{
		TenantID: uuid.New(), RouteID: uuid.New(), Target: domain.OperationalInactive,
	})
	var te *domain.InvalidOperationalTransitionError
	require.ErrorAs(t, err, &te)
}

func TestPublishRoute_NoGeometry(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), Status: domain.RouteStatusDraft}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{})
	uc := application.NewPublishRouteUseCase(&stubRouteRepo{route: rt}, stubTenantCfg{}, stubVehicleReader{}, stubTenantDestReaderConfig{}, stubPassengerReader{}, &stubPickupReader{}, detail, nil)
	_, err := uc.Execute(context.Background(), uuid.New(), rt.ID)
	var ng *domain.NoGeometryError
	require.ErrorAs(t, err, &ng)
}

func TestDetailBuilder_Warnings(t *testing.T) {
	rt := &domain.Route{
		ID: uuid.New(), TenantID: uuid.New(), VehicleID: uuid.New(),
		Status: domain.RouteStatusPublished, OperationalStatus: domain.OperationalActive, ApprovalStatus: domain.ApprovalApproved,
	}
	dur := 200
	rt.EstimatedTravelDurationMin = &dur
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{stops: []domain.RoutePickupStop{{}}})
	out, err := detail.Build(context.Background(), rt, nil)
	require.NoError(t, err)
	require.False(t, out.DurationOK)
	require.True(t, out.IsOperable)
}

func TestCreateRoute_RepoValidateError(t *testing.T) {
	repo := &stubRouteRepoConfig{validateErr: errors.New("cross tenant")}
	uc := application.NewCreateRouteUseCase(repo, stubCarrierReader{}, stubVehicleReaderConfig{}, stubDriverReader{}, stubTenantDestReaderConfig{})
	_, err := uc.Execute(context.Background(), application.CreateRouteInput{
		TenantID: uuid.New(), Name: "R", Code: "X", CarrierID: stubTestCarrierID, VehicleID: uuid.New(), DriverID: uuid.New(),
	})
	require.Error(t, err)
}

func TestUpdateRoute_ArchivedImmutable(t *testing.T) {
	rt := &domain.Route{Status: domain.RouteStatusArchived}
	uc := application.NewUpdateRouteUseCase(&stubRouteRepo{route: rt}, stubCarrierReader{}, stubVehicleReaderConfig{}, stubDriverReader{}, stubTenantDestReaderConfig{})
	_, err := uc.Execute(context.Background(), application.UpdateRouteInput{TenantID: uuid.New(), ID: uuid.New(), Name: "X", Code: "Y", CarrierID: stubTestCarrierID, VehicleID: uuid.New(), DriverID: uuid.New()})
	var rim *domain.RouteImmutableError
	require.ErrorAs(t, err, &rim)
}

func TestUpdateRoute_HappyPath(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), Status: domain.RouteStatusDraft}
	uc := application.NewUpdateRouteUseCase(&stubRouteRepo{route: rt}, stubCarrierReader{}, stubVehicleReaderConfig{}, stubDriverReader{}, stubTenantDestReaderConfig{})
	out, err := uc.Execute(context.Background(), application.UpdateRouteInput{
		TenantID: rt.TenantID, ID: rt.ID, Name: "New", Code: "NC", CarrierID: stubTestCarrierID, VehicleID: uuid.New(), DriverID: uuid.New(), ArrivalDeadline: "09:00",
	})
	require.NoError(t, err)
	require.Equal(t, "New", out.Name)
}

func TestPatchRoute_Archive(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), VehicleID: uuid.New(), Status: domain.RouteStatusDraft}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{})
	uc := application.NewPatchRouteUseCase(&stubRouteRepo{route: rt}, stubCarrierReader{}, stubVehicleReaderConfig{}, stubDriverReader{}, stubTenantDestReaderConfig{}, stubPassengerReader{}, detail, nil)
	arch := domain.RouteStatusArchived
	out, err := uc.Execute(context.Background(), application.PatchRouteInput{TenantID: rt.TenantID, ID: rt.ID, Status: &arch})
	require.NoError(t, err)
	require.Equal(t, domain.RouteStatusArchived, out.Route.Status)
}

func TestPatchRoute_DenyPublishViaPatch(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), VehicleID: uuid.New(), Status: domain.RouteStatusDraft}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{})
	uc := application.NewPatchRouteUseCase(&stubRouteRepo{route: rt}, stubCarrierReader{}, stubVehicleReaderConfig{}, stubDriverReader{}, stubTenantDestReaderConfig{}, stubPassengerReader{}, detail, nil)
	pub := domain.RouteStatusPublished
	_, err := uc.Execute(context.Background(), application.PatchRouteInput{TenantID: rt.TenantID, ID: rt.ID, Status: &pub})
	var st *domain.StatusTransitionNotAllowedError
	require.ErrorAs(t, err, &st)
}

func TestPatchRoute_ClientImmutable(t *testing.T) {
	t.Skip("client_id removed; tenant-scoped routes no longer expose client_id")
}

func TestRejectRouteProposal_HappyPath(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), Status: domain.RouteStatusDraft, ApprovalStatus: domain.ApprovalAwaitingApproval}
	store := &stubGenStore{execID: uuid.New(), pending: 0}
	uc := application.NewRejectRouteProposalUseCase(&stubRouteRepo{route: rt}, store)
	require.NoError(t, uc.Execute(context.Background(), rt.TenantID, rt.ID))
}

func TestMarkOperationalStatus_HappyPath(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), OperationalStatus: domain.OperationalInactive}
	uc := application.NewMarkRouteOperationalStatusUseCase(&stubRouteRepo{route: rt})
	require.NoError(t, uc.Execute(context.Background(), application.MarkOperationalInput{
		TenantID: rt.TenantID, RouteID: rt.ID, Target: domain.OperationalActive,
	}))
}

func TestAssignPassengers_NoGeocoded(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), VehicleID: uuid.New()}
	uc := application.NewAssignPassengersUseCase(&stubRouteRepo{route: rt}, stubPassengerReader{}, stubVehicleReaderConfig{}, &recordingBinder{})
	err := uc.Execute(context.Background(), application.AssignPassengersInput{
		TenantID: rt.TenantID, RouteID: rt.ID, PassengerIDs: []uuid.UUID{uuid.New()},
	})
	var ng *domain.NoGeocodedPassengersError
	require.ErrorAs(t, err, &ng)
}

func TestListRouteGenerationExecutions_Empty(t *testing.T) {
	uc := application.NewListRouteGenerationExecutionsUseCase(&stubGenStore{})
	out, err := uc.Execute(context.Background(), application.ListRouteGenerationExecutionsInput{TenantID: uuid.New()})
	require.NoError(t, err)
	require.Empty(t, out.Items)
}

func TestApproveDurationOverride_NoDuration(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), VehicleID: uuid.New()}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{})
	uc := application.NewApproveDurationOverrideUseCase(&stubRouteRepo{route: rt}, stubTenantDestReaderConfig{}, stubTenantCfg{}, detail)
	_, err := uc.Execute(context.Background(), rt.TenantID, rt.ID, uuid.New())
	require.Error(t, err)
}

func TestBulkRouteProposals_Empty(t *testing.T) {
	approve := application.NewApproveRouteProposalUseCase(&stubRouteRepo{}, &stubGenStore{})
	reject := application.NewRejectRouteProposalUseCase(&stubRouteRepo{}, &stubGenStore{})
	uc := application.NewBulkRouteProposalsUseCase(approve, reject)
	out, err := uc.Execute(context.Background(), application.BulkRouteProposalsInput{TenantID: uuid.New(), RouteIDs: nil, Approve: true})
	require.NoError(t, err)
	require.Equal(t, 0, out.Processed)
}

func TestGetRouteGenerationExecution_HappyPath(t *testing.T) {
	uc := application.NewGetRouteGenerationExecutionUseCase(&stubGenStore{}, &stubRouteRepo{route: &domain.Route{ID: uuid.New()}})
	out, err := uc.Execute(context.Background(), uuid.New(), uuid.New())
	require.NoError(t, err)
	require.NotEmpty(t, out.Links)
}

func TestRegenerateRouteGeneration_Delegates(t *testing.T) {
	inner := application.NewGenerateRoutesUseCase(nil, nil, nil, nil, nil, stubCarrierReader{}, nil, nil, nil, nil, nil)
	uc := application.NewRegenerateRouteGenerationUseCase(inner)
	_, err := uc.Execute(context.Background(), application.GenerateRoutesInput{Mode: "bad"})
	require.Error(t, err)
}

func TestReorderRouteStops_EmptyIDs(t *testing.T) {
	uc := application.NewReorderRouteStopsUseCase(&stubRouteRepo{}, stubReorderer{})
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), nil)
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
}

func TestReorderRouteStops_HappyPath(t *testing.T) {
	rid := uuid.New()
	rt := &domain.Route{ID: rid, TenantID: uuid.New(), ApprovalStatus: domain.ApprovalApproved}
	uc := application.NewReorderRouteStopsUseCase(&stubRouteRepo{route: rt}, stubReorderer{})
	out, err := uc.Execute(context.Background(), rt.TenantID, rid, []uuid.UUID{uuid.New()})
	require.NoError(t, err)
	require.Equal(t, domain.ApprovalAwaitingApproval, out.ApprovalStatus)
}

type stubReorderer struct{}

func (stubReorderer) ReorderPickupPointsForRoute(context.Context, uuid.UUID, uuid.UUID, []uuid.UUID) error {
	return nil
}

func TestFinalizeInactiveWorker_RunOnce(t *testing.T) {
	rid := uuid.New()
	tid := uuid.New()
	repo := &stubRouteRepoListPending{
		stubRouteRepo: stubRouteRepo{route: &domain.Route{ID: rid, TenantID: tid, OperationalStatus: domain.OperationalInactivePending}},
		pending:       []domain.PendingRoute{{TenantID: tid, RouteID: rid}},
	}
	mark := application.NewMarkRouteOperationalStatusUseCase(repo)
	w := application.NewFinalizeRouteDeactivationWorker(repo, stubRouteExecReader{}, mark)
	w.RunOnce(context.Background(), nil)
	require.Equal(t, domain.OperationalInactive, repo.route.OperationalStatus)
}

type stubRouteRepoListPending struct {
	stubRouteRepo
	pending []domain.PendingRoute
	listErr error
}

func (s *stubRouteRepoListPending) ListRoutesPendingInactive(context.Context, int) ([]domain.PendingRoute, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	return s.pending, nil
}

func TestMergeWarnings(t *testing.T) {
	out := application.MergeWarnings([]string{"a"}, "b")
	require.Len(t, out, 2)
	out2 := application.MergeWarnings(out, "b")
	require.Len(t, out2, 2)
}

func TestPatchRoute_UpdateName(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), CarrierID: stubTestCarrierID, VehicleID: uuid.New(), Status: domain.RouteStatusDraft, Name: "Old"}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{})
	uc := application.NewPatchRouteUseCase(&stubRouteRepo{route: rt}, stubCarrierReader{}, stubVehicleReaderConfig{}, stubDriverReader{}, stubTenantDestReaderConfig{}, stubPassengerReader{}, detail, nil)
	name := "New Name"
	out, err := uc.Execute(context.Background(), application.PatchRouteInput{TenantID: rt.TenantID, ID: rt.ID, Name: &name})
	require.NoError(t, err)
	require.Equal(t, "New Name", out.Route.Name)
}

func TestBulkRouteProposals_RejectOne(t *testing.T) {
	rid := uuid.New()
	rt := &domain.Route{ID: rid, Status: domain.RouteStatusDraft, ApprovalStatus: domain.ApprovalAwaitingApproval}
	store := &stubGenStore{execID: uuid.New(), pending: 0}
	reject := application.NewRejectRouteProposalUseCase(&stubRouteRepo{route: rt}, store)
	uc := application.NewBulkRouteProposalsUseCase(application.NewApproveRouteProposalUseCase(&stubRouteRepo{route: rt}, store), reject)
	out, err := uc.Execute(context.Background(), application.BulkRouteProposalsInput{TenantID: uuid.New(), RouteIDs: []uuid.UUID{rid}, Approve: false})
	require.NoError(t, err)
	require.Equal(t, 1, out.Processed)
}

func TestGenerateRoutes_RedistributeNoRoutes(t *testing.T) {
	uc := application.NewGenerateRoutesUseCase(
		nil, nil, nil,
		&stubPassengerMotor{eligible: []domain.MotorPassenger{{ID: uuid.New(), Lat: 1, Lng: 2}}},
		nil, stubCarrierReader{}, nil, nil, nil,
		stubRouteMotorReader{count: 0},
		nil,
	)
	_, err := uc.Execute(context.Background(), application.GenerateRoutesInput{
		TenantID: uuid.New(), UserID: uuid.New(), CarrierID: stubTestCarrierID,
		Mode: domain.GenerateModeRedistribute, PassengerIDs: []uuid.UUID{uuid.New()},
	})
	var rnr *domain.RedistributeNoRoutesError
	require.ErrorAs(t, err, &rnr)
}

func TestPatchRoute_ArchiveBlockedByActiveExecutions(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), VehicleID: uuid.New(), Status: domain.RouteStatusDraft}
	repo := &stubRouteRepoActiveExec{stubRouteRepo: stubRouteRepo{route: rt}}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{})
	uc := application.NewPatchRouteUseCase(repo, stubCarrierReader{}, stubVehicleReaderConfig{}, stubDriverReader{}, stubTenantDestReaderConfig{}, stubPassengerReader{}, detail, nil)
	arch := domain.RouteStatusArchived
	_, err := uc.Execute(context.Background(), application.PatchRouteInput{TenantID: rt.TenantID, ID: rt.ID, Status: &arch})
	var ae *domain.ActiveExecutionsBlockArchiveError
	require.ErrorAs(t, err, &ae)
}

type stubRouteRepoActiveExec struct {
	stubRouteRepo
}

func (s *stubRouteRepoActiveExec) HasActiveExecutions(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return true, nil
}

func TestApproveDurationOverride_HappyPath(t *testing.T) {
	dur := 200
	poly := "x"
	rt := &domain.Route{
		ID: uuid.New(), TenantID: uuid.New(), VehicleID: uuid.New(),
		EstimatedTravelDurationMin: &dur, EncodedPolyline: &poly,
	}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{})
	uc := application.NewApproveDurationOverrideUseCase(&stubRouteRepo{route: rt}, stubTenantDestReaderConfig{}, stubTenantCfg{}, detail)
	out, err := uc.Execute(context.Background(), rt.TenantID, rt.ID, uuid.New())
	require.NoError(t, err)
	require.True(t, out.DurationOK)
}

func TestHeadExecution(t *testing.T) {
	uc := application.NewGetRouteGenerationExecutionUseCase(&stubGenStore{}, &stubRouteRepo{})
	ex, err := uc.HeadExecution(context.Background(), uuid.New(), uuid.New())
	require.NoError(t, err)
	require.NotNil(t, ex)
}

func TestCreateRoute_CarrierRequired(t *testing.T) {
	uc := application.NewCreateRouteUseCase(&stubRouteRepoConfig{}, stubCarrierReader{}, stubVehicleReaderConfig{}, stubDriverReader{}, stubTenantDestReaderConfig{})
	_, err := uc.Execute(context.Background(), application.CreateRouteInput{
		TenantID: uuid.New(), Name: "R", Code: "C1", VehicleID: uuid.New(), DriverID: uuid.New(),
	})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	require.Equal(t, "carrier_id", ve.Field)
}

func TestCreateRoute_UnitCostNegative(t *testing.T) {
	uc := application.NewCreateRouteUseCase(&stubRouteRepoConfig{}, stubCarrierReader{}, stubVehicleReaderConfig{}, stubDriverReader{}, stubTenantDestReaderConfig{})
	neg := -1.0
	_, err := uc.Execute(context.Background(), application.CreateRouteInput{
		TenantID: uuid.New(), Name: "R", Code: "C1", CarrierID: stubTestCarrierID,
		VehicleID: uuid.New(), DriverID: uuid.New(), UnitCost: &neg,
	})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	require.Equal(t, "unit_cost", ve.Field)
}

func TestCreateRoute_UnitCostHappyPath(t *testing.T) {
	cost := 125.50
	uc := application.NewCreateRouteUseCase(&stubRouteRepoConfig{}, stubCarrierReader{}, stubVehicleReaderConfig{}, stubDriverReader{}, stubTenantDestReaderConfig{})
	out, err := uc.Execute(context.Background(), application.CreateRouteInput{
		TenantID: uuid.New(), Name: "R", Code: "C1", CarrierID: stubTestCarrierID,
		VehicleID: uuid.New(), DriverID: uuid.New(), ArrivalDeadline: "08:00", UnitCost: &cost,
	})
	require.NoError(t, err)
	require.NotNil(t, out.UnitCost)
	require.Equal(t, cost, *out.UnitCost)
}

func TestCreateRoute_CarrierInactive(t *testing.T) {
	uc := application.NewCreateRouteUseCase(&stubRouteRepoConfig{}, stubCarrierReader{status: "inactive"}, stubVehicleReaderConfig{}, stubDriverReader{}, stubTenantDestReaderConfig{})
	_, err := uc.Execute(context.Background(), application.CreateRouteInput{
		TenantID: uuid.New(), Name: "R", Code: "C1", CarrierID: stubTestCarrierID,
		VehicleID: uuid.New(), DriverID: uuid.New(),
	})
	var cie *domain.CarrierInactiveError
	require.ErrorAs(t, err, &cie)
}

func TestCreateRoute_VehicleCarrierMismatch(t *testing.T) {
	otherCarrier := uuid.New()
	uc := application.NewCreateRouteUseCase(&stubRouteRepoConfig{}, stubCarrierReader{}, stubVehicleReaderConfig{carrierID: otherCarrier}, stubDriverReader{}, stubTenantDestReaderConfig{})
	_, err := uc.Execute(context.Background(), application.CreateRouteInput{
		TenantID: uuid.New(), Name: "R", Code: "C1", CarrierID: stubTestCarrierID,
		VehicleID: uuid.New(), DriverID: uuid.New(),
	})
	var vcm *domain.VehicleCarrierMismatchError
	require.ErrorAs(t, err, &vcm)
}

func TestPatchRoute_UnitCostHappyPath(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), CarrierID: stubTestCarrierID, VehicleID: uuid.New(), Status: domain.RouteStatusDraft}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{})
	uc := application.NewPatchRouteUseCase(&stubRouteRepo{route: rt}, stubCarrierReader{}, stubVehicleReaderConfig{}, stubDriverReader{}, stubTenantDestReaderConfig{}, stubPassengerReader{}, detail, nil)
	cost := 99.0
	out, err := uc.Execute(context.Background(), application.PatchRouteInput{TenantID: rt.TenantID, ID: rt.ID, UnitCost: &cost})
	require.NoError(t, err)
	require.NotNil(t, out.Route.UnitCost)
	require.Equal(t, cost, *out.Route.UnitCost)
}

func TestPatchRoute_UnitCostNegative(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), CarrierID: stubTestCarrierID, VehicleID: uuid.New(), Status: domain.RouteStatusDraft}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{})
	uc := application.NewPatchRouteUseCase(&stubRouteRepo{route: rt}, stubCarrierReader{}, stubVehicleReaderConfig{}, stubDriverReader{}, stubTenantDestReaderConfig{}, stubPassengerReader{}, detail, nil)
	neg := -0.01
	_, err := uc.Execute(context.Background(), application.PatchRouteInput{TenantID: rt.TenantID, ID: rt.ID, UnitCost: &neg})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	require.Equal(t, "unit_cost", ve.Field)
}
