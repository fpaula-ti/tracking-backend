package application

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	passengerdomain "github.com/FlavioVilaca/tracking/internal/passenger/domain"
	routedomain "github.com/FlavioVilaca/tracking/internal/route/domain"
	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

func TestOperationalPassengerRowsFromList_excludesContinuationOrigin(t *testing.T) {
	t.Parallel()
	p1 := uuid.New()
	p2 := uuid.New()
	pp := uuid.New()
	rows := []passengerdomain.Passenger{
		{ID: p1, Name: "A", PickupPointID: &pp},
		{ID: p2, Name: "B", PickupPointID: &pp},
	}
	excl := map[uuid.UUID]struct{}{p1: {}}
	got := operationalPassengerRowsFromList(rows, excl)
	require.Len(t, got, 1)
	require.Equal(t, p2, got[0].ID)
	require.Equal(t, "B", got[0].Name)
}

func TestOperationalPassengerRowsFromList_carriesPhotoURL(t *testing.T) {
	t.Parallel()
	u := "https://cdn.example/p.png"
	pp := uuid.New()
	rows := []passengerdomain.Passenger{
		{ID: uuid.New(), Name: "João", PickupPointID: &pp, PhotoURL: &u},
	}
	got := operationalPassengerRowsFromList(rows, nil)
	require.Len(t, got, 1)
	require.NotNil(t, got[0].PhotoURL)
	require.Equal(t, u, *got[0].PhotoURL)
}

type opViewExecGetter struct {
	ex *rexecd.RouteExecution
}

func (g opViewExecGetter) Execute(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	return g.ex, nil
}

type opViewRouteRepo struct {
	rt *routedomain.Route
}

func (r opViewRouteRepo) GetByID(context.Context, uuid.UUID, uuid.UUID) (*routedomain.Route, error) {
	return r.rt, nil
}
func (opViewRouteRepo) ValidateRouteAssignments(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) error {
	panic("ni")
}
func (opViewRouteRepo) Create(context.Context, *routedomain.Route) error { panic("ni") }
func (opViewRouteRepo) List(context.Context, routedomain.RouteFilter) ([]routedomain.Route, int, error) {
	panic("ni")
}
func (opViewRouteRepo) Update(context.Context, *routedomain.Route) error { panic("ni") }
func (opViewRouteRepo) UpdateGeometry(context.Context, uuid.UUID, uuid.UUID, string, float64, int, bool) error {
	panic("ni")
}
func (opViewRouteRepo) UpdateStatus(context.Context, uuid.UUID, uuid.UUID, routedomain.RouteStatus) error {
	panic("ni")
}
func (opViewRouteRepo) ApproveDurationOverride(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	panic("ni")
}
func (opViewRouteRepo) Publish(context.Context, uuid.UUID, uuid.UUID, json.RawMessage) error { panic("ni") }
func (opViewRouteRepo) HasActiveExecutions(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	panic("ni")
}
func (opViewRouteRepo) SetOperationalStatus(context.Context, uuid.UUID, uuid.UUID, routedomain.OperationalStatus) error {
	panic("ni")
}
func (opViewRouteRepo) ListRoutesPendingInactive(context.Context, int) ([]routedomain.PendingRoute, error) {
	panic("ni")
}
func (opViewRouteRepo) NextInternalCodeSequence(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	panic("ni")
}
func (opViewRouteRepo) SetApprovalStatus(context.Context, uuid.UUID, uuid.UUID, routedomain.ApprovalStatus) error {
	panic("ni")
}
func (opViewRouteRepo) HardDeleteProposalRoute(context.Context, uuid.UUID, uuid.UUID) error { panic("ni") }
func (opViewRouteRepo) GetLatestRouteVehicleDriverDeadline(context.Context, uuid.UUID, uuid.UUID) (uuid.UUID, uuid.UUID, string, error) {
	panic("ni")
}

type opViewPickupRepo struct {
	pps []passengerdomain.PickupPoint
}

func (p opViewPickupRepo) ListByRoute(context.Context, uuid.UUID, uuid.UUID) ([]passengerdomain.PickupPoint, error) {
	return p.pps, nil
}
func (opViewPickupRepo) Create(context.Context, *passengerdomain.PickupPoint) error { panic("ni") }
func (opViewPickupRepo) GetByID(context.Context, uuid.UUID, uuid.UUID) (*passengerdomain.PickupPoint, error) {
	panic("ni")
}
func (opViewPickupRepo) Update(context.Context, *passengerdomain.PickupPoint) error { panic("ni") }
func (opViewPickupRepo) BulkUpdateSequenceOrder(context.Context, []passengerdomain.SequenceOrderUpdate) error {
	panic("ni")
}
func (opViewPickupRepo) MaxSequenceOrder(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	panic("ni")
}
func (opViewPickupRepo) Delete(context.Context, uuid.UUID, uuid.UUID) error { panic("ni") }

type opViewPassengerRepo struct {
	rows []passengerdomain.Passenger
}

func (p opViewPassengerRepo) List(context.Context, passengerdomain.PassengerFilter) ([]passengerdomain.Passenger, int, error) {
	return p.rows, len(p.rows), nil
}
func (opViewPassengerRepo) Create(context.Context, *passengerdomain.Passenger) error { panic("ni") }
func (opViewPassengerRepo) GetByID(context.Context, uuid.UUID, uuid.UUID) (*passengerdomain.Passenger, error) {
	panic("ni")
}
func (opViewPassengerRepo) GetByUserID(context.Context, uuid.UUID, uuid.UUID) (*passengerdomain.Passenger, error) {
	panic("ni")
}
func (opViewPassengerRepo) Update(context.Context, *passengerdomain.Passenger) error { panic("ni") }
func (opViewPassengerRepo) UpdateStatus(context.Context, uuid.UUID, uuid.UUID, passengerdomain.PassengerStatus) error {
	panic("ni")
}
func (opViewPassengerRepo) UpdatePickupPoint(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	panic("ni")
}
func (opViewPassengerRepo) UpdateRouteAndPickup(context.Context, uuid.UUID, uuid.UUID, *uuid.UUID, *uuid.UUID) error {
	panic("ni")
}
func (opViewPassengerRepo) ClearPickupPoint(context.Context, uuid.UUID, uuid.UUID) error { panic("ni") }
func (opViewPassengerRepo) CountActiveAtPickupPoint(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	panic("ni")
}
func (opViewPassengerRepo) CountActiveOnRoute(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	panic("ni")
}
func (opViewPassengerRepo) CountPassengersLinkedToPickupPoint(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	panic("ni")
}
func (opViewPassengerRepo) ExistsActivePassengerWithDocumentDigits(context.Context, uuid.UUID, string) (bool, error) {
	panic("ni")
}

type opViewEventRepo struct {
	resolved []uuid.UUID
}

func (e opViewEventRepo) InsertEvent(context.Context, *rexecd.ExecutionEvent) error { panic("ni") }
func (e opViewEventRepo) FindByClientEventID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.ExecutionEvent, error) {
	panic("ni")
}
func (e opViewEventRepo) ListPassengerIDsBoardingResolvedForExecution(context.Context, uuid.UUID, uuid.UUID) ([]uuid.UUID, error) {
	return e.resolved, nil
}

func TestGetDriverRouteOperationalViewUseCase_Execute(t *testing.T) {
	t.Parallel()
	tid := uuid.New()
	userID := uuid.New()
	exID := uuid.New()
	routeID := uuid.New()
	ppID := uuid.New()
	paxID := uuid.New()
	originID := uuid.New()
	pubVer := 2
	poly := "abc"
	ex := &rexecd.RouteExecution{
		ID: exID, TenantID: tid, RouteID: routeID, EffectiveDriverID: uuid.New(),
		RoutePublishedVersion: &pubVer, ContingenciaRef: &originID,
	}
	rt := &routedomain.Route{
		ID: routeID, Name: "Rota Op", Code: "R-1", PublishedVersion: 3, EncodedPolyline: &poly,
	}
	pp := passengerdomain.PickupPoint{
		ID: ppID, RouteID: routeID, SequenceOrder: 2, ReferenceName: "Parada B", Lat: -23.5, Lng: -46.6,
	}
	ppFirst := passengerdomain.PickupPoint{
		ID: uuid.New(), RouteID: routeID, SequenceOrder: 1, ReferenceName: "Parada A", Lat: -23.4, Lng: -46.5,
	}
	paxKeep := passengerdomain.Passenger{ID: paxID, Name: "Keep", PickupPointID: &ppID}
	paxSkip := passengerdomain.Passenger{ID: uuid.New(), Name: "Skip", PickupPointID: &ppID}

	uc := NewGetDriverRouteOperationalViewUseCase(
		opViewExecGetter{ex: ex},
		opViewRouteRepo{rt: rt},
		opViewPickupRepo{pps: []passengerdomain.PickupPoint{pp, ppFirst}},
		opViewPassengerRepo{rows: []passengerdomain.Passenger{paxKeep, paxSkip}},
		opViewEventRepo{resolved: []uuid.UUID{paxSkip.ID}},
	)
	out, err := uc.Execute(context.Background(), tid, userID, exID)
	require.NoError(t, err)
	require.Equal(t, "Rota Op", out.RouteName)
	require.True(t, out.RouteVersionMismatch)
	require.Len(t, out.PickupStops, 2)
	require.Equal(t, 1, out.PickupStops[0].SequenceOrder)
	require.Len(t, out.Passengers, 1)
	require.Equal(t, paxID, out.Passengers[0].ID)
}
