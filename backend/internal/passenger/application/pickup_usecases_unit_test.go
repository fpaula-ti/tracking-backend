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

type fakePickupCreateAssigner struct {
	repo    *listPickupRepo
	lastPP  *domain.PickupPoint
	lastIDs []uuid.UUID
}

func (f *fakePickupCreateAssigner) CreatePickupAndAssignPassengers(ctx context.Context, pp *domain.PickupPoint, ids []uuid.UUID) error {
	f.lastPP = pp
	f.lastIDs = ids
	return f.repo.Create(ctx, pp)
}

type listPickupRepo struct {
	byRoute map[uuid.UUID][]domain.PickupPoint
	byID    map[uuid.UUID]*domain.PickupPoint
	created []*domain.PickupPoint
}

func (r *listPickupRepo) Create(_ context.Context, pp *domain.PickupPoint) error {
	r.created = append(r.created, pp)
	r.byID[pp.ID] = pp
	r.byRoute[pp.RouteID] = append(r.byRoute[pp.RouteID], *pp)
	return nil
}
func (r *listPickupRepo) GetByID(_ context.Context, _, id uuid.UUID) (*domain.PickupPoint, error) {
	p, ok := r.byID[id]
	if !ok {
		return nil, &domain.PickupPointNotFoundError{}
	}
	return p, nil
}
func (r *listPickupRepo) ListByRoute(_ context.Context, _, routeID uuid.UUID) ([]domain.PickupPoint, error) {
	return r.byRoute[routeID], nil
}
func (r *listPickupRepo) Update(_ context.Context, pp *domain.PickupPoint) error {
	r.byID[pp.ID] = pp
	return nil
}
func (r *listPickupRepo) BulkUpdateSequenceOrder(context.Context, []domain.SequenceOrderUpdate) error {
	return nil
}
func (r *listPickupRepo) MaxSequenceOrder(_ context.Context, _, routeID uuid.UUID) (int, error) {
	max := 0
	for _, p := range r.byRoute[routeID] {
		if p.SequenceOrder > max {
			max = p.SequenceOrder
		}
	}
	return max, nil
}
func (r *listPickupRepo) Delete(context.Context, uuid.UUID, uuid.UUID) error { return nil }

func TestCreatePickupPointUseCase_HappyPath(t *testing.T) {
	tenantID := uuid.New()
	routeID := uuid.New()
	clientID := uuid.New()
	passID := uuid.New()
	repo := &listPickupRepo{byRoute: map[uuid.UUID][]domain.PickupPoint{}, byID: map[uuid.UUID]*domain.PickupPoint{}}
	assigner := &fakePickupCreateAssigner{repo: repo}
	rr := &fakeRouteReader{
		clientID: clientID, vehicleID: uuid.New(),
	}
	rrAnchor := &fakeRouteReader{
		clientID: clientID, vehicleID: uuid.New(),
	}
	_ = rrAnchor
	uc := application.NewCreatePickupPointUseCase(repo, &fakeRouteReaderWithAnchor{fakeRouteReader: *rr, clientLat: -23.55, clientLng: -46.63}, fakeTenantCfg{minM: 50}, assigner)

	pp, err := uc.Execute(context.Background(), application.CreatePickupPointInput{
		TenantID: tenantID, RouteID: routeID, PassengerIDs: []uuid.UUID{passID},
		ReferenceName: "Parada", Lat: -23.551, Lng: -46.631,
	})
	require.NoError(t, err)
	require.NotNil(t, pp)
	require.NotNil(t, assigner.lastPP)
	assert.Equal(t, passID, assigner.lastIDs[0])
}

type fakeRouteReaderWithAnchor struct {
	fakeRouteReader
	clientLat, clientLng float64
}

func (f *fakeRouteReaderWithAnchor) GetRoutePickupAnchorContext(context.Context, uuid.UUID, uuid.UUID) (*domain.RoutePickupAnchorContext, error) {
	return &domain.RoutePickupAnchorContext{
		ClientID: f.clientID, VehicleID: f.vehicleID, ClientLat: f.clientLat, ClientLng: f.clientLng,
	}, nil
}

func TestListAndGetPickupPointUseCases(t *testing.T) {
	tenantID := uuid.New()
	routeID := uuid.New()
	ppID := uuid.New()
	repo := &listPickupRepo{
		byRoute: map[uuid.UUID][]domain.PickupPoint{
			routeID: {{ID: ppID, TenantID: tenantID, RouteID: routeID, ReferenceName: "P", Lat: -23.5, Lng: -46.6, SequenceOrder: 1}},
		},
		byID: map[uuid.UUID]*domain.PickupPoint{
			ppID: {ID: ppID, TenantID: tenantID, RouteID: routeID, ReferenceName: "P", Lat: -23.5, Lng: -46.6, SequenceOrder: 1},
		},
	}
	rr := &fakeRouteReader{clientID: uuid.New(), vehicleID: uuid.New()}

	listUC := application.NewListPickupPointsByRouteUseCase(repo, rr)
	list, err := listUC.Execute(context.Background(), tenantID, routeID)
	require.NoError(t, err)
	require.Len(t, list, 1)

	getUC := application.NewGetPickupPointUseCase(repo, rr)
	got, err := getUC.Execute(context.Background(), tenantID, routeID, ppID)
	require.NoError(t, err)
	assert.Equal(t, "P", got.ReferenceName)
}

func TestUpdatePickupPointUseCase_UpdatesLatLng(t *testing.T) {
	tenantID := uuid.New()
	routeID := uuid.New()
	ppID := uuid.New()
	repo := &listPickupRepo{
		byRoute: map[uuid.UUID][]domain.PickupPoint{
			routeID: {{ID: ppID, TenantID: tenantID, RouteID: routeID, ReferenceName: "P", Lat: -23.55, Lng: -46.63, SequenceOrder: 1}},
		},
		byID: map[uuid.UUID]*domain.PickupPoint{
			ppID: {ID: ppID, TenantID: tenantID, RouteID: routeID, ReferenceName: "P", Lat: -23.55, Lng: -46.63, SequenceOrder: 1},
		},
	}
	rr := &fakeRouteReaderWithAnchor{
		fakeRouteReader: fakeRouteReader{clientID: uuid.New(), vehicleID: uuid.New()},
		clientLat:       -23.5, clientLng: -46.6,
	}
	lat, lng := -23.551, -46.631
	uc := application.NewUpdatePickupPointUseCase(repo, rr, fakeTenantCfg{minM: 0})
	got, err := uc.Execute(context.Background(), application.UpdatePickupPointInput{
		TenantID: tenantID, RouteID: routeID, PickupID: ppID, Lat: &lat, Lng: &lng,
	})
	require.NoError(t, err)
	assert.InDelta(t, lat, got.Lat, 1e-6)
	assert.InDelta(t, lng, got.Lng, 1e-6)
}

func TestCreatePickupPointUseCase_InvalidCoordinates(t *testing.T) {
	repo := &listPickupRepo{byRoute: map[uuid.UUID][]domain.PickupPoint{}, byID: map[uuid.UUID]*domain.PickupPoint{}}
	uc := application.NewCreatePickupPointUseCase(
		repo,
		&fakeRouteReaderWithAnchor{fakeRouteReader: fakeRouteReader{clientID: uuid.New(), vehicleID: uuid.New()}},
		fakeTenantCfg{minM: 50},
		&fakePickupCreateAssigner{repo: repo},
	)
	_, err := uc.Execute(context.Background(), application.CreatePickupPointInput{
		TenantID: uuid.New(), RouteID: uuid.New(), PassengerIDs: []uuid.UUID{uuid.New()},
		ReferenceName: "Parada", Lat: 91, Lng: 0,
	})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "lat", ve.Field)
}

func TestUpdatePickupPointUseCase_InvalidSequenceOrder(t *testing.T) {
	tenantID := uuid.New()
	routeID := uuid.New()
	ppID := uuid.New()
	repo := &listPickupRepo{
		byID: map[uuid.UUID]*domain.PickupPoint{
			ppID: {ID: ppID, TenantID: tenantID, RouteID: routeID, ReferenceName: "P", Lat: -23.55, Lng: -46.63, SequenceOrder: 1},
		},
	}
	seq := 0
	uc := application.NewUpdatePickupPointUseCase(repo, &fakeRouteReader{}, fakeTenantCfg{minM: 0})
	_, err := uc.Execute(context.Background(), application.UpdatePickupPointInput{
		TenantID: tenantID, RouteID: routeID, PickupID: ppID, SequenceOrder: &seq,
	})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "sequence_order", ve.Field)
}

func TestUpdatePickupPointUseCase_PickupWrongRoute(t *testing.T) {
	tenantID := uuid.New()
	routeID := uuid.New()
	otherRoute := uuid.New()
	ppID := uuid.New()
	repo := &listPickupRepo{
		byID: map[uuid.UUID]*domain.PickupPoint{
			ppID: {ID: ppID, TenantID: tenantID, RouteID: otherRoute, ReferenceName: "P", Lat: -23.55, Lng: -46.63},
		},
	}
	uc := application.NewUpdatePickupPointUseCase(repo, &fakeRouteReader{}, fakeTenantCfg{minM: 0})
	_, err := uc.Execute(context.Background(), application.UpdatePickupPointInput{
		TenantID: tenantID, RouteID: routeID, PickupID: ppID,
	})
	var nfe *domain.PickupPointNotFoundError
	require.ErrorAs(t, err, &nfe)
}

func TestUpdatePickupPointUseCase_InvalidCoordinatesAfterUpdate(t *testing.T) {
	tenantID := uuid.New()
	routeID := uuid.New()
	ppID := uuid.New()
	repo := &listPickupRepo{
		byRoute: map[uuid.UUID][]domain.PickupPoint{
			routeID: {{ID: ppID, TenantID: tenantID, RouteID: routeID, ReferenceName: "P", Lat: -23.55, Lng: -46.63, SequenceOrder: 1}},
		},
		byID: map[uuid.UUID]*domain.PickupPoint{
			ppID: {ID: ppID, TenantID: tenantID, RouteID: routeID, ReferenceName: "P", Lat: -23.55, Lng: -46.63, SequenceOrder: 1},
		},
	}
	lat := 95.0
	uc := application.NewUpdatePickupPointUseCase(repo, &fakeRouteReader{}, fakeTenantCfg{minM: 0})
	_, err := uc.Execute(context.Background(), application.UpdatePickupPointInput{
		TenantID: tenantID, RouteID: routeID, PickupID: ppID, Lat: &lat,
	})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "lat", ve.Field)
}

func TestDeletePickupPointUseCase_NoActivePassengers(t *testing.T) {
	tenantID := uuid.New()
	routeID := uuid.New()
	ppID := uuid.New()
	repo := &listPickupRepo{
		byID: map[uuid.UUID]*domain.PickupPoint{
			ppID: {ID: ppID, TenantID: tenantID, RouteID: routeID},
		},
	}
	passRepo := newFakePassengerRepo()
	uc := application.NewDeletePickupPointUseCase(repo, passRepo, &fakeRouteReader{})
	require.NoError(t, uc.Execute(context.Background(), tenantID, routeID, ppID))
}
