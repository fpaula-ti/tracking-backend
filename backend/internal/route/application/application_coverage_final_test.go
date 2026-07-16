package application_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/route/application"
	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

type recordingAudit struct {
	count int
}

func (r *recordingAudit) Record(context.Context, auditdomain.Event) {
	r.count++
}

func TestPublishRoute_ArchivedImmutable(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), Status: domain.RouteStatusArchived}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{})
	uc := application.NewPublishRouteUseCase(&stubRouteRepo{route: rt}, stubTenantCfg{}, stubVehicleReader{}, stubClientReaderConfig{}, stubPassengerReader{}, &stubPickupReader{}, detail, nil)
	_, err := uc.Execute(context.Background(), uuid.New(), rt.ID)
	var rim *domain.RouteImmutableError
	require.ErrorAs(t, err, &rim)
}

func TestPublishRoute_ClientInactive(t *testing.T) {
	poly, dur := "abc", 30
	rt := &domain.Route{
		ID: uuid.New(), TenantID: uuid.New(), ClientID: uuid.New(), VehicleID: uuid.New(),
		Status: domain.RouteStatusDraft, EncodedPolyline: &poly, EstimatedTravelDurationMin: &dur,
	}
	ppID := uuid.New()
	stops := []domain.RoutePickupStop{{ID: ppID, Lat: -23.55, Lng: -46.63}}
	pass := &stubPassengerReaderPublish{paxPerPoint: map[uuid.UUID]int{ppID: 1}}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, pass, &stubPickupReader{stops: stops})
	uc := application.NewPublishRouteUseCase(
		&stubRouteRepo{route: rt}, stubTenantCfg{}, stubVehicleReader{},
		stubClientReaderConfig{status: "inactive"}, pass, &stubPickupReader{stops: stops}, detail, nil,
	)
	_, err := uc.Execute(context.Background(), rt.TenantID, rt.ID)
	var ci *domain.ClientInactiveError
	require.ErrorAs(t, err, &ci)
}

func TestPublishRoute_VehicleUnavailable(t *testing.T) {
	poly, dur := "abc", 30
	rt := &domain.Route{
		ID: uuid.New(), TenantID: uuid.New(), ClientID: uuid.New(), VehicleID: uuid.New(),
		Status: domain.RouteStatusDraft, EncodedPolyline: &poly, EstimatedTravelDurationMin: &dur,
	}
	ppID := uuid.New()
	stops := []domain.RoutePickupStop{{ID: ppID, Lat: -23.55, Lng: -46.63}}
	pass := &stubPassengerReaderPublish{paxPerPoint: map[uuid.UUID]int{ppID: 1}}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReaderConfig{status: "maintenance"}, pass, &stubPickupReader{stops: stops})
	uc := application.NewPublishRouteUseCase(
		&stubRouteRepo{route: rt}, stubTenantCfg{}, stubVehicleReaderConfig{status: "maintenance"},
		stubClientReaderConfig{}, pass, &stubPickupReader{stops: stops}, detail, nil,
	)
	_, err := uc.Execute(context.Background(), rt.TenantID, rt.ID)
	var vu *domain.VehicleUnavailableError
	require.ErrorAs(t, err, &vu)
}

func TestPublishRoute_NoPickupPoints(t *testing.T) {
	poly, dur := "abc", 30
	rt := &domain.Route{
		ID: uuid.New(), TenantID: uuid.New(), ClientID: uuid.New(), VehicleID: uuid.New(),
		Status: domain.RouteStatusDraft, EncodedPolyline: &poly, EstimatedTravelDurationMin: &dur,
	}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{})
	uc := application.NewPublishRouteUseCase(
		&stubRouteRepo{route: rt}, stubTenantCfg{}, stubVehicleReader{}, stubClientReaderConfig{},
		stubPassengerReader{}, &stubPickupReader{}, detail, nil,
	)
	_, err := uc.Execute(context.Background(), rt.TenantID, rt.ID)
	var npp *domain.NoActivePickupPointsError
	require.ErrorAs(t, err, &npp)
}

func TestPublishRoute_WithWarnings(t *testing.T) {
	poly, dur := "abc", 30
	pp1, pp2 := uuid.New(), uuid.New()
	rt := &domain.Route{
		ID: uuid.New(), TenantID: uuid.New(), ClientID: uuid.New(), VehicleID: uuid.New(),
		Status: domain.RouteStatusDraft, EncodedPolyline: &poly, EstimatedTravelDurationMin: &dur,
	}
	stops := []domain.RoutePickupStop{{ID: pp1, Lat: -23.55, Lng: -46.63}, {ID: pp2, Lat: -23.55001, Lng: -46.63001}}
	pass := &stubPassengerReaderPublish{paxPerPoint: map[uuid.UUID]int{pp1: 0, pp2: 2}}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{minStopM: 5000}, stubVehicleReader{}, pass, &stubPickupReader{stops: stops})
	audit := &recordingAudit{}
	uc := application.NewPublishRouteUseCase(
		&stubRouteRepo{route: rt}, stubTenantCfg{minStopM: 5000}, stubVehicleReader{}, stubClientReaderConfig{},
		pass, &stubPickupReader{stops: stops}, detail, audit,
	)
	ctx := platformmw.WithUserID(context.Background(), uuid.New())
	ctx = platformmw.WithUserRole(ctx, "tenant_admin")
	out, err := uc.Execute(ctx, rt.TenantID, rt.ID)
	require.NoError(t, err)
	require.Contains(t, out.Detail.Warnings, "empty_pickup_points")
	require.Contains(t, out.Detail.Warnings, "min_stop_distance_violation")
	require.Equal(t, 1, audit.count)
}

func TestPatchRoute_InvalidStatusValue(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), ClientID: uuid.New(), VehicleID: uuid.New(), Status: domain.RouteStatusDraft}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{})
	uc := application.NewPatchRouteUseCase(&stubRouteRepo{route: rt}, stubVehicleReaderConfig{}, stubDriverReader{}, stubClientReaderConfig{}, stubPassengerReader{}, detail, nil)
	bad := domain.RouteStatus("bogus")
	_, err := uc.Execute(context.Background(), application.PatchRouteInput{TenantID: rt.TenantID, ID: rt.ID, Status: &bad})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
}

func TestPatchRoute_ArchivedModifyBlocked(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), ClientID: uuid.New(), VehicleID: uuid.New(), Status: domain.RouteStatusArchived}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{})
	uc := application.NewPatchRouteUseCase(&stubRouteRepo{route: rt}, stubVehicleReaderConfig{}, stubDriverReader{}, stubClientReaderConfig{}, stubPassengerReader{}, detail, nil)
	name := "X"
	_, err := uc.Execute(context.Background(), application.PatchRouteInput{TenantID: rt.TenantID, ID: rt.ID, Name: &name})
	var rim *domain.RouteImmutableError
	require.ErrorAs(t, err, &rim)
}

func TestPatchRoute_EmptyName(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), ClientID: uuid.New(), VehicleID: uuid.New(), Status: domain.RouteStatusDraft}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{})
	uc := application.NewPatchRouteUseCase(&stubRouteRepo{route: rt}, stubVehicleReaderConfig{}, stubDriverReader{}, stubClientReaderConfig{}, stubPassengerReader{}, detail, nil)
	empty := "   "
	_, err := uc.Execute(context.Background(), application.PatchRouteInput{TenantID: rt.TenantID, ID: rt.ID, Name: &empty})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
}

func TestPatchRoute_ArchiveWithAudit(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), ClientID: uuid.New(), VehicleID: uuid.New(), Status: domain.RouteStatusDraft}
	pass := &stubPassengerReaderPublishCount{active: 5}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, pass, &stubPickupReader{})
	audit := &recordingAudit{}
	uc := application.NewPatchRouteUseCase(&stubRouteRepo{route: rt}, stubVehicleReaderConfig{}, stubDriverReader{}, stubClientReaderConfig{}, pass, detail, audit)
	arch := domain.RouteStatusArchived
	ctx := platformmw.WithUserID(context.Background(), uuid.New())
	ctx = platformmw.WithUserRole(ctx, "tenant_admin")
	out, err := uc.Execute(ctx, application.PatchRouteInput{TenantID: rt.TenantID, ID: rt.ID, Status: &arch})
	require.NoError(t, err)
	require.Equal(t, 5, out.AffectedPassengersCount)
	require.Equal(t, 1, audit.count)
}

func TestMarkOperationalStatus_InvalidTarget(t *testing.T) {
	uc := application.NewMarkRouteOperationalStatusUseCase(&stubRouteRepo{route: &domain.Route{OperationalStatus: domain.OperationalInactive}})
	err := uc.Execute(context.Background(), application.MarkOperationalInput{
		TenantID: uuid.New(), RouteID: uuid.New(), Target: domain.OperationalStatus("bad"),
	})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
}

func TestMarkOperationalStatus_Idempotent(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), OperationalStatus: domain.OperationalActive}
	uc := application.NewMarkRouteOperationalStatusUseCase(&stubRouteRepo{route: rt})
	require.NoError(t, uc.Execute(context.Background(), application.MarkOperationalInput{
		TenantID: rt.TenantID, RouteID: rt.ID, Target: domain.OperationalActive,
	}))
}

func TestMarkOperationalStatus_ActiveToInactivePending(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), OperationalStatus: domain.OperationalActive}
	uc := application.NewMarkRouteOperationalStatusUseCase(&stubRouteRepo{route: rt})
	require.NoError(t, uc.Execute(context.Background(), application.MarkOperationalInput{
		TenantID: rt.TenantID, RouteID: rt.ID, Target: domain.OperationalInactivePending,
	}))
	require.Equal(t, domain.OperationalInactivePending, rt.OperationalStatus)
}

func TestMarkOperationalStatus_InactivePendingToInactive(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), OperationalStatus: domain.OperationalInactivePending}
	uc := application.NewMarkRouteOperationalStatusUseCase(&stubRouteRepo{route: rt})
	require.NoError(t, uc.Execute(context.Background(), application.MarkOperationalInput{
		TenantID: rt.TenantID, RouteID: rt.ID, Target: domain.OperationalInactive,
	}))
	require.Equal(t, domain.OperationalInactive, rt.OperationalStatus)
}

func TestFinalizeInactiveWorker_RunCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	repo := &stubRouteRepoListPending{}
	mark := application.NewMarkRouteOperationalStatusUseCase(repo)
	w := application.NewFinalizeRouteDeactivationWorker(repo, stubRouteExecReader{}, mark)
	go func() {
		time.Sleep(30 * time.Millisecond)
		cancel()
	}()
	w.Run(ctx, 10*time.Millisecond, slog.Default())
}

func TestFinalizeInactiveWorker_ListError(t *testing.T) {
	repo := &stubRouteRepoListPending{listErr: errors.New("db down")}
	mark := application.NewMarkRouteOperationalStatusUseCase(repo)
	w := application.NewFinalizeRouteDeactivationWorker(repo, stubRouteExecReader{}, mark)
	w.RunOnce(context.Background(), slog.Default())
}

func TestFinalizeInactiveWorker_SkipInProgress(t *testing.T) {
	rid, tid := uuid.New(), uuid.New()
	repo := &stubRouteRepoListPending{
		stubRouteRepo: stubRouteRepo{route: &domain.Route{ID: rid, TenantID: tid, OperationalStatus: domain.OperationalInactivePending}},
		pending:       []domain.PendingRoute{{TenantID: tid, RouteID: rid}},
	}
	mark := application.NewMarkRouteOperationalStatusUseCase(repo)
	w := application.NewFinalizeRouteDeactivationWorker(repo, stubRouteExecReader{inProg: true}, mark)
	w.RunOnce(context.Background(), nil)
	require.Equal(t, domain.OperationalInactivePending, repo.route.OperationalStatus)
}

func TestFinalizeInactiveWorker_ExecReaderError(t *testing.T) {
	rid, tid := uuid.New(), uuid.New()
	repo := &stubRouteRepoListPending{
		pending: []domain.PendingRoute{{TenantID: tid, RouteID: rid}},
	}
	mark := application.NewMarkRouteOperationalStatusUseCase(repo)
	w := application.NewFinalizeRouteDeactivationWorker(repo, stubRouteExecReader{err: errors.New("exec err")}, mark)
	w.RunOnce(context.Background(), slog.Default())
}

func TestGenerateRoutes_NoTemplateRoute(t *testing.T) {
	repo := &stubRouteRepoGen{}
	uc := application.NewGenerateRoutesUseCase(
		repo, &stubGenStoreMutable{}, stubGenEngine{}, &stubPassengerMotor{eligible: []domain.MotorPassenger{{ID: uuid.New(), Lat: 1, Lng: 2}}},
		stubClientReaderConfig{}, stubVehicleReaderConfig{}, stubDriverReader{},
		stubContractReader{info: domain.MotorContractInfo{VehicleCapacity: 50, VehicleCategory: "bus"}},
		stubRouteMotorReader{}, &recordingBinder{},
	)
	_, err := uc.Execute(context.Background(), application.GenerateRoutesInput{
		TenantID: uuid.New(), UserID: uuid.New(), ClientID: uuid.New(),
		Mode: domain.GenerateModeCreate, PassengerIDs: []uuid.UUID{uuid.New()},
	})
	var ntr *domain.NoTemplateRouteError
	require.ErrorAs(t, err, &ntr)
}

func TestGenerateRoutes_ClientInactive(t *testing.T) {
	clientID := uuid.New()
	repo := &stubRouteRepoGen{stubRouteRepo: stubRouteRepo{route: &domain.Route{ClientID: clientID, VehicleID: uuid.New()}}}
	uc := application.NewGenerateRoutesUseCase(
		repo, &stubGenStoreMutable{}, stubGenEngine{}, &stubPassengerMotor{eligible: []domain.MotorPassenger{{ID: uuid.New(), Lat: 1, Lng: 2}}},
		stubClientReaderConfig{status: "inactive"}, stubVehicleReaderConfig{}, stubDriverReader{},
		stubContractReader{info: domain.MotorContractInfo{VehicleCapacity: 50, VehicleCategory: "bus"}},
		stubRouteMotorReader{}, &recordingBinder{},
	)
	_, err := uc.Execute(context.Background(), application.GenerateRoutesInput{
		TenantID: uuid.New(), UserID: uuid.New(), ClientID: clientID,
		Mode: domain.GenerateModeCreate, PassengerIDs: []uuid.UUID{uuid.New()},
	})
	var ci *domain.ClientInactiveError
	require.ErrorAs(t, err, &ci)
}

func TestGenerateRoutes_EngineError(t *testing.T) {
	clientID := uuid.New()
	repo := &stubRouteRepoGen{stubRouteRepo: stubRouteRepo{route: &domain.Route{ClientID: clientID, VehicleID: uuid.New()}}}
	uc := application.NewGenerateRoutesUseCase(
		repo, &stubGenStoreMutable{}, stubGenEngine{err: &domain.RoutingUnavailableError{}},
		&stubPassengerMotor{eligible: []domain.MotorPassenger{{ID: uuid.New(), Lat: 1, Lng: 2}}},
		stubClientReaderConfig{}, stubVehicleReaderConfig{}, stubDriverReader{},
		stubContractReader{info: domain.MotorContractInfo{VehicleCapacity: 50, VehicleCategory: "bus"}},
		stubRouteMotorReader{}, &recordingBinder{},
	)
	_, err := uc.Execute(context.Background(), application.GenerateRoutesInput{
		TenantID: uuid.New(), UserID: uuid.New(), ClientID: clientID,
		Mode: domain.GenerateModeCreate, PassengerIDs: []uuid.UUID{uuid.New()},
	})
	var rue *domain.RoutingUnavailableError
	require.ErrorAs(t, err, &rue)
}

func TestGenerateRoutes_CreateMultipleProposals(t *testing.T) {
	tenantID := uuid.New()
	clientID := uuid.New()
	pid := uuid.New()
	vid := uuid.New()
	repo := &stubRouteRepoGen{stubRouteRepo: stubRouteRepo{route: &domain.Route{VehicleID: vid, ClientID: clientID}}}
	engine := stubGenEngine{proposals: []domain.ProposedRoute{
		{Name: "P1", VehicleID: vid, PickupStops: []domain.ProposedPickupStop{{PassengerIDs: []uuid.UUID{pid}}}, FactoryLat: 1, FactoryLng: 2},
		{Name: "P2", VehicleID: vid, PickupStops: []domain.ProposedPickupStop{{PassengerIDs: []uuid.UUID{pid}}}, FactoryLat: 1, FactoryLng: 2},
	}}
	pass := &stubPassengerMotor{eligible: []domain.MotorPassenger{{ID: pid, Lat: 1, Lng: 2}}}
	uc := application.NewGenerateRoutesUseCase(
		repo, &stubGenStoreMutable{}, engine, pass, stubClientReaderConfig{}, stubVehicleReaderConfig{},
		stubDriverReader{}, stubContractReader{info: domain.MotorContractInfo{Modality: "open", VehicleCapacity: 50, VehicleCategory: "bus"}},
		stubRouteMotorReader{}, &recordingBinder{},
	)
	_, err := uc.Execute(context.Background(), application.GenerateRoutesInput{
		TenantID: tenantID, UserID: uuid.New(), ClientID: clientID,
		Mode: domain.GenerateModeCreate, PassengerIDs: []uuid.UUID{pid},
	})
	require.NoError(t, err)
	require.Len(t, repo.created, 2)
}

func TestApproveDurationOverride_ClientInactive(t *testing.T) {
	dur := 200
	poly := "x"
	rt := &domain.Route{
		ID: uuid.New(), TenantID: uuid.New(), ClientID: uuid.New(), VehicleID: uuid.New(),
		EstimatedTravelDurationMin: &dur, EncodedPolyline: &poly,
	}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{})
	uc := application.NewApproveDurationOverrideUseCase(&stubRouteRepo{route: rt}, stubClientReaderConfig{status: "inactive"}, stubTenantCfg{}, detail)
	_, err := uc.Execute(context.Background(), rt.TenantID, rt.ID, uuid.New())
	var ci *domain.ClientInactiveError
	require.ErrorAs(t, err, &ci)
}

func TestApproveDurationOverride_NotNeeded(t *testing.T) {
	dur := 30
	poly := "x"
	rt := &domain.Route{
		ID: uuid.New(), TenantID: uuid.New(), ClientID: uuid.New(), VehicleID: uuid.New(),
		EstimatedTravelDurationMin: &dur, EncodedPolyline: &poly,
	}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{})
	uc := application.NewApproveDurationOverrideUseCase(&stubRouteRepo{route: rt}, stubClientReaderConfig{}, stubTenantCfg{}, detail)
	_, err := uc.Execute(context.Background(), rt.TenantID, rt.ID, uuid.New())
	var dne *domain.DurationOverrideNotNeededError
	require.ErrorAs(t, err, &dne)
}

func TestApproveRouteProposal_StorePendingError(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), Status: domain.RouteStatusDraft, ApprovalStatus: domain.ApprovalAwaitingApproval}
	store := &stubGenStoreErr{pendingErr: errors.New("no pending")}
	uc := application.NewApproveRouteProposalUseCase(&stubRouteRepo{route: rt}, store)
	_, err := uc.Execute(context.Background(), rt.TenantID, rt.ID)
	require.Error(t, err)
}

func TestRejectRouteProposal_ClosesExecution(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), Status: domain.RouteStatusDraft, ApprovalStatus: domain.ApprovalAwaitingApproval}
	store := &stubGenStore{execID: uuid.New(), pending: 0}
	uc := application.NewRejectRouteProposalUseCase(&stubRouteRepo{route: rt}, store)
	require.NoError(t, uc.Execute(context.Background(), rt.TenantID, rt.ID))
}

func TestBulkRouteProposals_MixedApprove(t *testing.T) {
	rid := uuid.New()
	rt := &domain.Route{ID: rid, TenantID: uuid.New(), Status: domain.RouteStatusDraft, ApprovalStatus: domain.ApprovalAwaitingApproval}
	store := &stubGenStore{execID: uuid.New(), pending: 1}
	approve := application.NewApproveRouteProposalUseCase(&stubRouteRepo{route: rt}, store)
	reject := application.NewRejectRouteProposalUseCase(&stubRouteRepo{route: rt}, store)
	uc := application.NewBulkRouteProposalsUseCase(approve, reject)
	out, err := uc.Execute(context.Background(), application.BulkRouteProposalsInput{
		TenantID: rt.TenantID, RouteIDs: []uuid.UUID{rid}, Approve: true,
	})
	require.NoError(t, err)
	require.Equal(t, 1, out.Processed)
}

type stubGenStoreErr struct {
	stubGenStore
	pendingErr error
}

func (s *stubGenStoreErr) PendingExecutionForRoute(context.Context, uuid.UUID, uuid.UUID) (uuid.UUID, error) {
	return uuid.Nil, s.pendingErr
}

type stubRouteExecReader struct {
	inProg bool
	err    error
}

func (s stubRouteExecReader) HasInProgress(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return s.inProg, s.err
}
