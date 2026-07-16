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

func TestMovePickupPoint_SameRoute(t *testing.T) {
	tenantID := uuid.New()
	clientID := uuid.New()
	routeID := uuid.New()
	passID := uuid.New()
	oldPickup := uuid.New()
	newPickup := uuid.New()

	repo := newFakePassengerRepo()
	repo.byID[passID] = &domain.Passenger{
		ID: passID, TenantID: tenantID, ClientID: clientID, Status: domain.PassengerStatusActive,
		RouteID: &routeID, PickupPointID: &oldPickup,
	}
	ppRepo := &fakePickupRepo{byID: map[uuid.UUID]*domain.PickupPoint{
		newPickup: {ID: newPickup, TenantID: tenantID, RouteID: routeID},
	}}
	mover := &fakeRouteMover{}
	uc := application.NewMovePickupPointUseCase(repo, ppRepo, &fakeRouteReader{clientID: clientID, vehicleID: uuid.New()}, &fakeVehicleReader{capacity: 10}, mover)

	out, err := uc.Execute(context.Background(), tenantID, passID, newPickup)
	require.NoError(t, err)
	require.NotNil(t, out)
	assert.Equal(t, routeID, mover.lastRoute)
	require.NotNil(t, mover.lastPickup)
	assert.Equal(t, newPickup, *mover.lastPickup)
}

func TestMovePickupPoint_CrossRouteChecksCapacity(t *testing.T) {
	tenantID := uuid.New()
	clientID := uuid.New()
	route1 := uuid.New()
	route2 := uuid.New()
	passID := uuid.New()
	newPickup := uuid.New()

	repo := newFakePassengerRepo()
	repo.byID[passID] = &domain.Passenger{
		ID: passID, TenantID: tenantID, ClientID: clientID, Status: domain.PassengerStatusActive,
		RouteID: &route1,
	}
	repo.countByRoute[route2] = 5
	ppRepo := &fakePickupRepo{byID: map[uuid.UUID]*domain.PickupPoint{
		newPickup: {ID: newPickup, TenantID: tenantID, RouteID: route2},
	}}
	uc := application.NewMovePickupPointUseCase(repo, ppRepo, &fakeRouteReader{clientID: clientID, vehicleID: uuid.New()}, &fakeVehicleReader{capacity: 5}, &fakeRouteMover{})

	_, err := uc.Execute(context.Background(), tenantID, passID, newPickup)
	var capErr *domain.CapacityExceededError
	require.ErrorAs(t, err, &capErr)
	assert.Equal(t, 5, capErr.Capacity)
}

func TestMovePickupPoint_InactivePassenger(t *testing.T) {
	tenantID := uuid.New()
	passID := uuid.New()
	repo := newFakePassengerRepo()
	repo.byID[passID] = &domain.Passenger{ID: passID, TenantID: tenantID, Status: domain.PassengerStatusInactive}
	uc := application.NewMovePickupPointUseCase(repo, &fakePickupRepo{byID: map[uuid.UUID]*domain.PickupPoint{}}, &fakeRouteReader{}, &fakeVehicleReader{}, &fakeRouteMover{})
	_, err := uc.Execute(context.Background(), tenantID, passID, uuid.New())
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "status", ve.Field)
}

func TestMovePickupPoint_ClientMismatch(t *testing.T) {
	tenantID := uuid.New()
	routeID := uuid.New()
	passID := uuid.New()
	newPickup := uuid.New()
	repo := newFakePassengerRepo()
	repo.byID[passID] = &domain.Passenger{
		ID: passID, TenantID: tenantID, ClientID: uuid.New(), Status: domain.PassengerStatusActive, RouteID: &routeID,
	}
	ppRepo := &fakePickupRepo{byID: map[uuid.UUID]*domain.PickupPoint{
		newPickup: {ID: newPickup, TenantID: tenantID, RouteID: routeID},
	}}
	uc := application.NewMovePickupPointUseCase(repo, ppRepo, &fakeRouteReader{clientID: uuid.New(), vehicleID: uuid.New()}, &fakeVehicleReader{capacity: 10}, &fakeRouteMover{})
	_, err := uc.Execute(context.Background(), tenantID, passID, newPickup)
	var cm *domain.ClientMismatchError
	require.ErrorAs(t, err, &cm)
}

type trackingPickupRepo struct {
	byRoute map[uuid.UUID][]domain.PickupPoint
	updates []domain.SequenceOrderUpdate
}

func (f *trackingPickupRepo) Create(context.Context, *domain.PickupPoint) error { return nil }
func (f *trackingPickupRepo) GetByID(_ context.Context, _, id uuid.UUID) (*domain.PickupPoint, error) {
	for _, list := range f.byRoute {
		for i := range list {
			if list[i].ID == id {
				p := list[i]
				return &p, nil
			}
		}
	}
	return nil, &domain.PickupPointNotFoundError{}
}
func (f *trackingPickupRepo) ListByRoute(_ context.Context, _, routeID uuid.UUID) ([]domain.PickupPoint, error) {
	return f.byRoute[routeID], nil
}
func (f *trackingPickupRepo) Update(context.Context, *domain.PickupPoint) error { return nil }
func (f *trackingPickupRepo) BulkUpdateSequenceOrder(_ context.Context, updates []domain.SequenceOrderUpdate) error {
	f.updates = append(f.updates, updates...)
	return nil
}
func (f *trackingPickupRepo) MaxSequenceOrder(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 0, nil
}
func (f *trackingPickupRepo) Delete(context.Context, uuid.UUID, uuid.UUID) error { return nil }

type fakeTenantCfg struct {
	minM  int
	snapM int
}

func (f fakeTenantCfg) GetMinStopDistanceM(context.Context, uuid.UUID) (int, error) {
	return f.minM, nil
}

func (f fakeTenantCfg) GetPickupPointSnapMaxM(context.Context, uuid.UUID) (int, error) {
	if f.snapM == 0 {
		return 80, nil
	}
	return f.snapM, nil
}

func TestReorderPickupPoints_HappyPath(t *testing.T) {
	tenantID := uuid.New()
	routeID := uuid.New()
	p1 := uuid.New()
	p2 := uuid.New()
	repo := &trackingPickupRepo{byRoute: map[uuid.UUID][]domain.PickupPoint{
		routeID: {
			{ID: p1, TenantID: tenantID, RouteID: routeID, SequenceOrder: 1, Lat: -23.55, Lng: -46.63},
			{ID: p2, TenantID: tenantID, RouteID: routeID, SequenceOrder: 2, Lat: -23.56, Lng: -46.64},
		},
	}}
	uc := application.NewReorderPickupPointsUseCase(repo, &fakeRouteReader{}, fakeTenantCfg{minM: 200})
	out, err := uc.Execute(context.Background(), tenantID, routeID, []uuid.UUID{p2, p1})
	require.NoError(t, err)
	require.Len(t, out, 2)
	require.Len(t, repo.updates, 2)
	assert.Equal(t, 1, repo.updates[0].SequenceOrder)
	assert.Equal(t, p2, repo.updates[0].ID)
}

func TestReorderPickupPoints_UnknownID(t *testing.T) {
	tenantID := uuid.New()
	routeID := uuid.New()
	p1 := uuid.New()
	repo := &trackingPickupRepo{byRoute: map[uuid.UUID][]domain.PickupPoint{
		routeID: {{ID: p1, TenantID: tenantID, RouteID: routeID, Lat: -23.55, Lng: -46.63}},
	}}
	uc := application.NewReorderPickupPointsUseCase(repo, &fakeRouteReader{}, fakeTenantCfg{minM: 0})
	_, err := uc.Execute(context.Background(), tenantID, routeID, []uuid.UUID{uuid.New()})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "pickup_point_ids", ve.Field)
}

func TestUpdatePassenger_NameAndDocument(t *testing.T) {
	tenantID := uuid.New()
	pid := uuid.New()
	repo := newFakePassengerRepo()
	repo.byID[pid] = &domain.Passenger{
		ID: pid, TenantID: tenantID, Name: "Old",
		ResidentialStreet: "Rua A", ResidentialCity: "City", ResidentialState: "SP",
	}
	uc := application.NewUpdatePassengerUseCase(repo)
	name := "New Name"
	doc := "12345678901"
	out, err := uc.Execute(context.Background(), application.UpdatePassengerInput{
		TenantID: tenantID, ID: pid, Name: &name, Document: &doc,
	})
	require.NoError(t, err)
	assert.Equal(t, "New Name", out.Name)
	require.NotNil(t, out.Document)
	assert.Equal(t, doc, *out.Document)
}

func TestUpdatePassenger_EmptyNameRejected(t *testing.T) {
	repo := newFakePassengerRepo()
	pid := uuid.New()
	repo.byID[pid] = &domain.Passenger{
		ID: pid, Name: "X", ResidentialStreet: "R", ResidentialCity: "C", ResidentialState: "SP",
	}
	uc := application.NewUpdatePassengerUseCase(repo)
	empty := "   "
	_, err := uc.Execute(context.Background(), application.UpdatePassengerInput{TenantID: uuid.New(), ID: pid, Name: &empty})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "name", ve.Field)
}
