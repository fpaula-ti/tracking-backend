package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/route/application"
	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

func TestCreateRoute_ClientInactive(t *testing.T) {
	repo := &stubRouteRepoConfig{}
	uc := application.NewCreateRouteUseCase(repo, stubCarrierReader{}, stubVehicleReaderConfig{}, stubDriverReader{}, stubTenantDestReaderConfig{status: "inactive"})
	_, err := uc.Execute(context.Background(), application.CreateRouteInput{
		TenantID: uuid.New(), Name: "R", Code: "C", CarrierID: stubTestCarrierID, VehicleID: uuid.New(), DriverID: uuid.New(),
	})
	var ci *domain.TenantSuspendedError
	require.ErrorAs(t, err, &ci)
}

func TestPatchRoute_ArchivedIdempotent(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), VehicleID: uuid.New(), Status: domain.RouteStatusArchived}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{})
	uc := application.NewPatchRouteUseCase(&stubRouteRepo{route: rt}, stubCarrierReader{}, stubVehicleReaderConfig{}, stubDriverReader{}, stubTenantDestReaderConfig{}, stubPassengerReader{}, detail, nil)
	arch := domain.RouteStatusArchived
	out, err := uc.Execute(context.Background(), application.PatchRouteInput{TenantID: rt.TenantID, ID: rt.ID, Status: &arch})
	require.NoError(t, err)
	require.Equal(t, domain.RouteStatusArchived, out.Route.Status)
}

func TestPatchRoute_DraftStatusDenied(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), VehicleID: uuid.New(), Status: domain.RouteStatusDraft}
	detail := application.NewRouteDetailBuilder(stubTenantCfg{}, stubVehicleReader{}, stubPassengerReader{}, &stubPickupReader{})
	uc := application.NewPatchRouteUseCase(&stubRouteRepo{route: rt}, stubCarrierReader{}, stubVehicleReaderConfig{}, stubDriverReader{}, stubTenantDestReaderConfig{}, stubPassengerReader{}, detail, nil)
	draft := domain.RouteStatusDraft
	_, err := uc.Execute(context.Background(), application.PatchRouteInput{TenantID: rt.TenantID, ID: rt.ID, Status: &draft})
	var st *domain.StatusTransitionNotAllowedError
	require.ErrorAs(t, err, &st)
}

func TestGenerateRoutes_WithVehicleOverride(t *testing.T) {
	tenantID := uuid.New()
		pid := uuid.New()
	vOverride := uuid.New()
	repo := &stubRouteRepoGen{stubRouteRepo: stubRouteRepo{route: &domain.Route{VehicleID: uuid.New()}}}
	store := &stubGenStoreMutable{}
	engine := stubGenEngine{proposals: []domain.ProposedRoute{{Name: "P", VehicleID: vOverride, PickupStops: []domain.ProposedPickupStop{{PassengerIDs: []uuid.UUID{pid}}}, FactoryLat: 1, FactoryLng: 2}}}
	pass := &stubPassengerMotor{eligible: []domain.MotorPassenger{{ID: pid, Lat: 1, Lng: 2}}}
	uc := application.NewGenerateRoutesUseCase(repo, store, engine, pass, stubTenantDestReaderConfig{}, stubCarrierReader{}, stubVehicleReaderConfig{},
		stubDriverReader{}, stubContractReader{info: domain.MotorContractInfo{VehicleCapacity: 50, VehicleCategory: "bus"}},
		stubRouteMotorReader{}, &recordingBinder{},
	)
	_, err := uc.Execute(context.Background(), application.GenerateRoutesInput{
		TenantID: tenantID, UserID: uuid.New(), CarrierID: stubTestCarrierID, Mode: domain.GenerateModeCreate,
		PassengerIDs: []uuid.UUID{pid}, VehicleID: &vOverride,
	})
	require.NoError(t, err)
}

func TestBulkRouteProposals_ApproveFail(t *testing.T) {
	rid := uuid.New()
	rt := &domain.Route{ID: rid, Status: domain.RouteStatusPublished, ApprovalStatus: domain.ApprovalApproved}
	approve := application.NewApproveRouteProposalUseCase(&stubRouteRepo{route: rt}, &stubGenStore{})
	reject := application.NewRejectRouteProposalUseCase(&stubRouteRepo{route: rt}, &stubGenStore{})
	uc := application.NewBulkRouteProposalsUseCase(approve, reject)
	out, err := uc.Execute(context.Background(), application.BulkRouteProposalsInput{TenantID: uuid.New(), RouteIDs: []uuid.UUID{rid}, Approve: true})
	require.NoError(t, err)
	require.Equal(t, 1, out.Failed)
}

func TestAssignPassengers_CapacityExceeded(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), VehicleID: uuid.New()}
	pass := &stubPassengerMotor{eligible: []domain.MotorPassenger{{ID: uuid.New(), Lat: 1, Lng: 2}, {ID: uuid.New(), Lat: 2, Lng: 3}}}
	uc := application.NewAssignPassengersUseCase(&stubRouteRepo{route: rt}, pass, stubVehicleReaderConfig{capacity: 1}, &recordingBinder{})
	err := uc.Execute(context.Background(), application.AssignPassengersInput{
		TenantID: rt.TenantID, RouteID: rt.ID, PassengerIDs: []uuid.UUID{pass.eligible[0].ID, pass.eligible[1].ID},
	})
	var ce *domain.CapacityExceededError
	require.ErrorAs(t, err, &ce)
}

func TestApproveRouteProposal_ClosesExecution(t *testing.T) {
	rt := &domain.Route{ID: uuid.New(), TenantID: uuid.New(), Status: domain.RouteStatusDraft, ApprovalStatus: domain.ApprovalAwaitingApproval}
	store := &stubGenStore{execID: uuid.New(), pending: 0}
	uc := application.NewApproveRouteProposalUseCase(&stubRouteRepo{route: rt}, store)
	_, err := uc.Execute(context.Background(), rt.TenantID, rt.ID)
	require.NoError(t, err)
}
