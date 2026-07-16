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

type fakeRouteApproval struct {
	marked []uuid.UUID
}

func (f *fakeRouteApproval) MarkRouteAwaitingApproval(_ context.Context, _ uuid.UUID, routeID uuid.UUID) error {
	f.marked = append(f.marked, routeID)
	return nil
}

type fakeRouteMover struct {
	lastTenant      uuid.UUID
	lastPassenger   uuid.UUID
	lastRoute       uuid.UUID
	lastPickup      *uuid.UUID
	err             error
}

func (f *fakeRouteMover) MovePassengerToRoute(_ context.Context, tenantID, passengerID, targetRouteID uuid.UUID, pickupPointID *uuid.UUID) error {
	f.lastTenant = tenantID
	f.lastPassenger = passengerID
	f.lastRoute = targetRouteID
	f.lastPickup = pickupPointID
	return f.err
}

type fakePassengerRepoMove struct {
	*fakePassengerRepo
}

func TestMovePassengerToRoute_MarksApproval(t *testing.T) {
	tenantID := uuid.New()
	clientID := uuid.New()
	routeID := uuid.New()
	pickupID := uuid.New()
	passID := uuid.New()

	prepo := newFakePassengerRepo()
	prepo.byID[passID] = &domain.Passenger{
		ID: passID, TenantID: tenantID, ClientID: clientID, Status: domain.PassengerStatusActive,
		PickupPointID: nil, RouteID: nil,
	}
	pmove := &fakePassengerRepoMove{fakePassengerRepo: prepo}
	ppRepo := &fakePickupRepo{byID: map[uuid.UUID]*domain.PickupPoint{
		pickupID: {ID: pickupID, TenantID: tenantID, RouteID: routeID},
	}}
	rr := &fakeRouteReader{clientID: clientID, vehicleID: uuid.New()}
	vr := &fakeVehicleReader{capacity: 10}
	pmove.countByRoute[routeID] = 3
	apr := &fakeRouteApproval{}
	mover := &fakeRouteMover{}

	uc := application.NewMovePassengerToRouteUseCase(pmove, ppRepo, rr, vr, apr, mover)
	pickupPtr := pickupID
	out, err := uc.Execute(context.Background(), application.MovePassengerToRouteInput{
		TenantID: tenantID, PassengerID: passID, TargetRouteID: routeID, PickupPointID: &pickupPtr,
	})
	require.NoError(t, err)
	require.NotNil(t, out)
	assert.Equal(t, pickupID, *mover.lastPickup)
	require.Len(t, apr.marked, 1)
	assert.Equal(t, routeID, apr.marked[0])
}

func TestMovePassengerToRoute_SameRouteSkipsCapacityHeadroom(t *testing.T) {
	tenantID := uuid.New()
	clientID := uuid.New()
	routeID := uuid.New()
	p1 := uuid.New()
	passID := uuid.New()

	prepo := newFakePassengerRepo()
	prepo.byID[passID] = &domain.Passenger{
		ID: passID, TenantID: tenantID, ClientID: clientID, Status: domain.PassengerStatusActive,
		PickupPointID: &p1, RouteID: &routeID,
	}
	pmove := &fakePassengerRepoMove{fakePassengerRepo: prepo}
	p2 := uuid.New()
	ppRepo := &fakePickupRepo{byID: map[uuid.UUID]*domain.PickupPoint{
		p2: {ID: p2, TenantID: tenantID, RouteID: routeID},
	}}
	rr := &fakeRouteReader{clientID: clientID, vehicleID: uuid.New()}
	vr := &fakeVehicleReader{capacity: 1}
	pmove.countByRoute[routeID] = 1 // full if we wrongly applied n+1
	apr := &fakeRouteApproval{}
	mover := &fakeRouteMover{}

	uc := application.NewMovePassengerToRouteUseCase(pmove, ppRepo, rr, vr, apr, mover)
	p2Ptr := p2
	_, err := uc.Execute(context.Background(), application.MovePassengerToRouteInput{
		TenantID: tenantID, PassengerID: passID, TargetRouteID: routeID, PickupPointID: &p2Ptr,
	})
	require.NoError(t, err)
}
