package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/passenger/application"
	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

func TestSnapPickupPointUseCase_HappyPathNoRoute(t *testing.T) {
	tenantID := uuid.New()
	uc := application.NewSnapPickupPointUseCase(
		stubRoadSnapper{result: domain.RoadSnapResult{Lat: -3.119, Lng: -60.021, DistanceM: 5}},
		&stubSnapPickupRepo{},
		stubSnapRouteReader{},
		stubSnapTenantCfg{snapMaxM: 50},
	)
	out, err := uc.Execute(context.Background(), application.SnapPickupPointInput{
		TenantID: tenantID, Lat: -3.12, Lng: -60.02,
	})
	require.NoError(t, err)
	assert.False(t, out.NearOtherStop)
	assert.InDelta(t, -3.119, out.Lat, 1e-6)
}

func TestSnapPickupPointUseCase_ZeroCoordsRejected(t *testing.T) {
	uc := application.NewSnapPickupPointUseCase(
		stubRoadSnapper{}, &stubSnapPickupRepo{}, stubSnapRouteReader{}, stubSnapTenantCfg{snapMaxM: 50},
	)
	_, err := uc.Execute(context.Background(), application.SnapPickupPointInput{TenantID: uuid.New(), Lat: 0, Lng: 0})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "coordinates", ve.Rule)
}

func TestGeocodePickupAddressUseCase_AddressTooLong(t *testing.T) {
	uc := application.NewGeocodePickupAddressUseCase(stubGeocoder{})
	long := strings.Repeat("a", 501)
	_, err := uc.Execute(context.Background(), application.GeocodePickupAddressInput{Address: long})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "max_length", ve.Rule)
}

func TestGeocodePickupAddressUseCase_GeocoderError(t *testing.T) {
	uc := application.NewGeocodePickupAddressUseCase(stubGeocoder{err: errors.New("upstream")})
	_, err := uc.Execute(context.Background(), application.GeocodePickupAddressInput{Address: "Rua A"})
	require.Error(t, err)
}

func TestGeocodePickupAddressUseCase_InvalidResultCoords(t *testing.T) {
	uc := application.NewGeocodePickupAddressUseCase(stubGeocoder{
		res: domain.GeocodeResult{Lat: 0, Lng: 0, FormattedAddress: "X"},
	})
	_, err := uc.Execute(context.Background(), application.GeocodePickupAddressInput{Address: "Rua A"})
	var nfe *domain.AddressNotFoundError
	require.ErrorAs(t, err, &nfe)
}

func TestCreatePickupPointUseCase_EmptyPassengerIDs(t *testing.T) {
	repo := &listPickupRepo{byRoute: map[uuid.UUID][]domain.PickupPoint{}, byID: map[uuid.UUID]*domain.PickupPoint{}}
	uc := application.NewCreatePickupPointUseCase(
		repo, &fakeRouteReaderWithAnchor{fakeRouteReader: fakeRouteReader{clientID: uuid.New(), vehicleID: uuid.New()}},
		fakeTenantCfg{minM: 50}, &fakePickupCreateAssigner{repo: repo},
	)
	_, err := uc.Execute(context.Background(), application.CreatePickupPointInput{
		TenantID: uuid.New(), RouteID: uuid.New(), PassengerIDs: nil, ReferenceName: "P", Lat: -23.55, Lng: -46.63,
	})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "passenger_ids", ve.Field)
}

func TestCreatePickupPointUseCase_InvalidReferenceName(t *testing.T) {
	repo := &listPickupRepo{byRoute: map[uuid.UUID][]domain.PickupPoint{}, byID: map[uuid.UUID]*domain.PickupPoint{}}
	uc := application.NewCreatePickupPointUseCase(
		repo, &fakeRouteReaderWithAnchor{fakeRouteReader: fakeRouteReader{clientID: uuid.New(), vehicleID: uuid.New()}},
		fakeTenantCfg{minM: 50}, &fakePickupCreateAssigner{repo: repo},
	)
	_, err := uc.Execute(context.Background(), application.CreatePickupPointInput{
		TenantID: uuid.New(), RouteID: uuid.New(), PassengerIDs: []uuid.UUID{uuid.New()},
		ReferenceName: "   ", Lat: -23.55, Lng: -46.63,
	})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "reference_name", ve.Field)
}

func TestGetPickupPointUseCase_WrongRoute(t *testing.T) {
	tenantID := uuid.New()
	routeID := uuid.New()
	otherRoute := uuid.New()
	ppID := uuid.New()
	repo := &listPickupRepo{
		byID: map[uuid.UUID]*domain.PickupPoint{
			ppID: {ID: ppID, TenantID: tenantID, RouteID: otherRoute},
		},
	}
	uc := application.NewGetPickupPointUseCase(repo, &fakeRouteReader{})
	_, err := uc.Execute(context.Background(), tenantID, routeID, ppID)
	var nfe *domain.PickupPointNotFoundError
	require.ErrorAs(t, err, &nfe)
}

type fakePassengerRepoActiveAtPickup struct {
	*fakePassengerRepo
	activeAt int
}

func (f *fakePassengerRepoActiveAtPickup) CountActiveAtPickupPoint(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return f.activeAt, nil
}

func TestDeletePickupPointUseCase_HasActivePassengers(t *testing.T) {
	tenantID := uuid.New()
	routeID := uuid.New()
	ppID := uuid.New()
	repo := &listPickupRepo{
		byID: map[uuid.UUID]*domain.PickupPoint{
			ppID: {ID: ppID, TenantID: tenantID, RouteID: routeID},
		},
	}
	passRepo := &fakePassengerRepoActiveAtPickup{fakePassengerRepo: newFakePassengerRepo(), activeAt: 2}
	uc := application.NewDeletePickupPointUseCase(repo, passRepo, &fakeRouteReader{})
	err := uc.Execute(context.Background(), tenantID, routeID, ppID)
	var active *domain.PickupHasActivePassengersError
	require.ErrorAs(t, err, &active)
}

func TestReorderPickupPointsUseCase_HappyPath(t *testing.T) {
	tenantID := uuid.New()
	routeID := uuid.New()
	p1, p2 := uuid.New(), uuid.New()
	repo := &listPickupRepo{
		byRoute: map[uuid.UUID][]domain.PickupPoint{
			routeID: {
				{ID: p1, TenantID: tenantID, RouteID: routeID, Lat: -23.55, Lng: -46.63, SequenceOrder: 1},
				{ID: p2, TenantID: tenantID, RouteID: routeID, Lat: -23.56, Lng: -46.64, SequenceOrder: 2},
			},
		},
		byID: map[uuid.UUID]*domain.PickupPoint{
			p1: {ID: p1, TenantID: tenantID, RouteID: routeID, Lat: -23.55, Lng: -46.63, SequenceOrder: 1},
			p2: {ID: p2, TenantID: tenantID, RouteID: routeID, Lat: -23.56, Lng: -46.64, SequenceOrder: 2},
		},
	}
	uc := application.NewReorderPickupPointsUseCase(repo, &fakeRouteReader{}, fakeTenantCfg{minM: 0})
	out, err := uc.Execute(context.Background(), tenantID, routeID, []uuid.UUID{p2, p1})
	require.NoError(t, err)
	require.Len(t, out, 2)
}

func TestMovePassengerToRoute_InactivePassenger(t *testing.T) {
	tenantID := uuid.New()
	passID := uuid.New()
	prepo := newFakePassengerRepo()
	prepo.byID[passID] = &domain.Passenger{ID: passID, TenantID: tenantID, Status: domain.PassengerStatusInactive}
	uc := application.NewMovePassengerToRouteUseCase(
		prepo, &fakePickupRepo{}, &fakeRouteReader{}, &fakeVehicleReader{}, &fakeRouteApproval{}, &fakeRouteMover{},
	)
	_, err := uc.Execute(context.Background(), application.MovePassengerToRouteInput{
		TenantID: tenantID, PassengerID: passID, TargetRouteID: uuid.New(),
	})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "status", ve.Field)
}

func TestMovePassengerToRoute_CapacityExceeded(t *testing.T) {
	tenantID := uuid.New()
	clientID := uuid.New()
	routeID := uuid.New()
	passID := uuid.New()
	prepo := newFakePassengerRepo()
	prepo.byID[passID] = &domain.Passenger{
		ID: passID, TenantID: tenantID, ClientID: clientID, Status: domain.PassengerStatusActive,
	}
	prepo.countByRoute[routeID] = 5
	uc := application.NewMovePassengerToRouteUseCase(
		prepo, &fakePickupRepo{}, &fakeRouteReader{clientID: clientID, vehicleID: uuid.New()},
		&fakeVehicleReader{capacity: 5}, &fakeRouteApproval{}, &fakeRouteMover{},
	)
	_, err := uc.Execute(context.Background(), application.MovePassengerToRouteInput{
		TenantID: tenantID, PassengerID: passID, TargetRouteID: routeID,
	})
	var capErr *domain.CapacityExceededError
	require.ErrorAs(t, err, &capErr)
}

func TestMovePassengerToRoute_PickupRouteMismatch(t *testing.T) {
	tenantID := uuid.New()
	clientID := uuid.New()
	targetRoute := uuid.New()
	otherRoute := uuid.New()
	pickupID := uuid.New()
	passID := uuid.New()
	prepo := newFakePassengerRepo()
	prepo.byID[passID] = &domain.Passenger{
		ID: passID, TenantID: tenantID, ClientID: clientID, Status: domain.PassengerStatusActive,
	}
	ppRepo := &fakePickupRepo{byID: map[uuid.UUID]*domain.PickupPoint{
		pickupID: {ID: pickupID, TenantID: tenantID, RouteID: otherRoute},
	}}
	uc := application.NewMovePassengerToRouteUseCase(
		prepo, ppRepo, &fakeRouteReader{clientID: clientID, vehicleID: uuid.New()},
		&fakeVehicleReader{capacity: 10}, &fakeRouteApproval{}, &fakeRouteMover{},
	)
	_, err := uc.Execute(context.Background(), application.MovePassengerToRouteInput{
		TenantID: tenantID, PassengerID: passID, TargetRouteID: targetRoute, PickupPointID: &pickupID,
	})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "pickup_point_id", ve.Field)
}

func TestMovePassengerToRoute_MarksSourceRouteApproval(t *testing.T) {
	tenantID := uuid.New()
	clientID := uuid.New()
	sourceRoute := uuid.New()
	targetRoute := uuid.New()
	pickupID := uuid.New()
	passID := uuid.New()
	prepo := newFakePassengerRepo()
	prepo.byID[passID] = &domain.Passenger{
		ID: passID, TenantID: tenantID, ClientID: clientID, Status: domain.PassengerStatusActive,
		RouteID: &sourceRoute, PickupPointID: &pickupID,
	}
	ppRepo := &fakePickupRepo{byID: map[uuid.UUID]*domain.PickupPoint{
		pickupID: {ID: pickupID, TenantID: tenantID, RouteID: targetRoute},
	}}
	apr := &fakeRouteApproval{}
	uc := application.NewMovePassengerToRouteUseCase(
		prepo, ppRepo, &fakeRouteReader{clientID: clientID, vehicleID: uuid.New()},
		&fakeVehicleReader{capacity: 10}, apr, &fakeRouteMover{},
	)
	_, err := uc.Execute(context.Background(), application.MovePassengerToRouteInput{
		TenantID: tenantID, PassengerID: passID, TargetRouteID: targetRoute, PickupPointID: &pickupID,
	})
	require.NoError(t, err)
	require.Len(t, apr.marked, 2)
	assert.Contains(t, apr.marked, targetRoute)
	assert.Contains(t, apr.marked, sourceRoute)
}
