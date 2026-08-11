package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/route/application"
	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// operationalRouteRepo embeds the complete port so this focused test only
// supplies the operations exercised by each manual-route use case.
type operationalRouteRepo struct {
	domain.RouteRepository
	route    *domain.Route
	created  *domain.Route
	approved domain.ApprovalStatus
}

func (r *operationalRouteRepo) Create(_ context.Context, route *domain.Route) error {
	r.created = route
	r.route = route
	return nil
}

func (*operationalRouteRepo) ValidateRouteAssignments(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return nil
}

func (r *operationalRouteRepo) NextInternalCodeSequence(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 7, nil
}

func (r *operationalRouteRepo) GetByID(context.Context, uuid.UUID, uuid.UUID) (*domain.Route, error) {
	return r.route, nil
}

func (r *operationalRouteRepo) SetApprovalStatus(_ context.Context, _ uuid.UUID, _ uuid.UUID, status domain.ApprovalStatus) error {
	r.approved = status
	r.route.ApprovalStatus = status
	return nil
}

type operationalCarrierReader struct{ domain.CarrierReader }

func (operationalCarrierReader) GetCarrierNameAndStatus(context.Context, uuid.UUID, uuid.UUID) (string, string, error) {
	return "Transportes Norte", "active", nil
}

type operationalVehicleReader struct {
	domain.VehicleReader
	carrierID uuid.UUID
}

func (operationalVehicleReader) GetVehicleCapacityAndStatus(context.Context, uuid.UUID, uuid.UUID) (int, string, error) {
	return 44, "active", nil
}

func (r operationalVehicleReader) GetVehicleCarrierID(context.Context, uuid.UUID, uuid.UUID) (uuid.UUID, error) {
	return r.carrierID, nil
}

type operationalDriverReader struct{ domain.DriverReader }

func (operationalDriverReader) GetDriverStatus(context.Context, uuid.UUID, uuid.UUID) (string, error) {
	return "active", nil
}

type operationalTenantReader struct{ domain.TenantDestinationReader }

func (operationalTenantReader) GetDestination(context.Context, uuid.UUID) (float64, float64, string, error) {
	return -3.12, -60.02, "active", nil
}

type operationalReorderer struct {
	domain.PickupSequenceReorderer
	got []uuid.UUID
}

func (r *operationalReorderer) ReorderPickupPointsForRoute(_ context.Context, _ uuid.UUID, _ uuid.UUID, ids []uuid.UUID) error {
	r.got = append([]uuid.UUID(nil), ids...)
	return nil
}

func TestCreateManualRoute_AssignsInternalCodeAndDraftState(t *testing.T) {
	repo := &operationalRouteRepo{}
	tenantID, carrierID, vehicleID, driverID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	created, err := application.NewCreateRouteUseCase(
		repo,
		operationalCarrierReader{},
		operationalVehicleReader{carrierID: carrierID},
		operationalDriverReader{},
		operationalTenantReader{},
	).Execute(context.Background(), application.CreateRouteInput{
		TenantID: tenantID, Name: "Rota manhã", Code: "MAN-01", CarrierID: carrierID,
		VehicleID: vehicleID, DriverID: driverID, ArrivalDeadline: "08:00",
	})
	require.NoError(t, err)
	require.Same(t, created, repo.created)
	require.Equal(t, "R-transportes-norte-0007", created.InternalCode)
	require.Equal(t, domain.RouteStatusDraft, created.Status)
	require.Equal(t, domain.ApprovalApproved, created.ApprovalStatus)
	require.Equal(t, domain.OperationalInactive, created.OperationalStatus)
}

func TestReorderManualRoute_RequiresPickupPointsAndRequestsApproval(t *testing.T) {
	tenantID, routeID := uuid.New(), uuid.New()
	repo := &operationalRouteRepo{route: &domain.Route{ID: routeID, TenantID: tenantID}}
	reorderer := &operationalReorderer{}
	uc := application.NewReorderRouteStopsUseCase(repo, reorderer)

	_, err := uc.Execute(context.Background(), tenantID, routeID, nil)
	var validation *domain.ValidationError
	require.ErrorAs(t, err, &validation)

	ids := []uuid.UUID{uuid.New(), uuid.New()}
	route, err := uc.Execute(context.Background(), tenantID, routeID, ids)
	require.NoError(t, err)
	require.Same(t, repo.route, route)
	require.Equal(t, ids, reorderer.got)
	require.Equal(t, domain.ApprovalAwaitingApproval, repo.approved)
}
