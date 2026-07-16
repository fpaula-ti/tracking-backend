package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/passenger/application"
	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

type fakeActivationReader struct {
	pending bool
	err     error
}

func (f fakeActivationReader) HasPendingActivation(context.Context, uuid.UUID) (bool, error) {
	return f.pending, f.err
}

func TestCreatePassenger_EmptyName(t *testing.T) {
	uc := application.NewCreatePassengerUseCase(newFakePassengerRepo(), &fakePickupRepo{}, &fakeRouteReader{}, &fakeVehicleReader{}, &fakeTxRepo{})
	_, err := uc.Execute(context.Background(), application.CreatePassengerInput{
		TenantID: uuid.New(), Name: "  ",
		ResidentialStreet: "R", ResidentialCity: "C", ResidentialState: "SP",
	})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "name", ve.Field)
}

func TestCreatePassenger_InvalidResidentialCoords(t *testing.T) {
	badLat := 999.0
	uc := application.NewCreatePassengerUseCase(newFakePassengerRepo(), &fakePickupRepo{}, &fakeRouteReader{}, &fakeVehicleReader{}, &fakeTxRepo{})
	_, err := uc.Execute(context.Background(), application.CreatePassengerInput{
		TenantID: uuid.New(), Name: "X", ClientID: uuid.New(),
		ResidentialStreet: "R", ResidentialCity: "C", ResidentialState: "SP",
		ResidentialLat: &badLat,
	})
	require.Error(t, err)
}

func TestCreatePassenger_CapacityExceeded(t *testing.T) {
	tenantID := uuid.New()
	clientID := uuid.New()
	routeID := uuid.New()
	pickupID := uuid.New()
	vehicleID := uuid.New()

	prepo := newFakePassengerRepo()
	prepo.countByRoute[routeID] = 5
	ppRepo := &fakePickupRepo{byID: map[uuid.UUID]*domain.PickupPoint{
		pickupID: {ID: pickupID, TenantID: tenantID, RouteID: routeID},
	}}
	uc := application.NewCreatePassengerUseCase(prepo, ppRepo, &fakeRouteReader{clientID: clientID, vehicleID: vehicleID}, &fakeVehicleReader{capacity: 5}, &fakeTxRepo{})

	_, err := uc.Execute(context.Background(), application.CreatePassengerInput{
		TenantID: tenantID, Name: "Full", ClientID: clientID, PickupPointID: &pickupID,
		ResidentialStreet: "R", ResidentialCity: "C", ResidentialState: "SP",
	})
	var capErr *domain.CapacityExceededError
	require.ErrorAs(t, err, &capErr)
}

func TestCreatePassenger_SuggestNearestPickup(t *testing.T) {
	tenantID := uuid.New()
	clientID := uuid.New()
	routeID := uuid.New()
	pickupID := uuid.New()
	otherID := uuid.New()
	vehicleID := uuid.New()
	lat := -23.55
	lng := -46.63

	tx := &fakeTxRepo{nextUserID: uuid.New(), nextPassengerID: uuid.New()}
	ppRepo := &fakePickupRepo{byID: map[uuid.UUID]*domain.PickupPoint{
		pickupID: {ID: pickupID, TenantID: tenantID, RouteID: routeID, Lat: -23.50, Lng: -46.60},
		otherID:  {ID: otherID, TenantID: tenantID, RouteID: routeID, Lat: -23.551, Lng: -46.631},
	}}
	uc := application.NewCreatePassengerUseCase(newFakePassengerRepo(), ppRepo, &fakeRouteReader{clientID: clientID, vehicleID: vehicleID}, &fakeVehicleReader{capacity: 10}, tx)
	out, err := uc.Execute(context.Background(), application.CreatePassengerInput{
		TenantID: tenantID, Name: "Near", ClientID: clientID, PickupPointID: &pickupID,
		ResidentialStreet: "R", ResidentialCity: "C", ResidentialState: "SP",
		ResidentialLat: &lat, ResidentialLng: &lng,
	})
	require.NoError(t, err)
	require.NotNil(t, out.SuggestedPickupPointID)
	assert.Equal(t, otherID, *out.SuggestedPickupPointID)
}

func TestCreatePassenger_PickupRouteMismatch(t *testing.T) {
	tenantID := uuid.New()
	pickupID := uuid.New()
	routeA := uuid.New()
	routeB := uuid.New()
	ppRepo := &fakePickupRepo{byID: map[uuid.UUID]*domain.PickupPoint{
		pickupID: {ID: pickupID, TenantID: tenantID, RouteID: routeA},
	}}
	uc := application.NewCreatePassengerUseCase(newFakePassengerRepo(), ppRepo, &fakeRouteReader{}, &fakeVehicleReader{}, &fakeTxRepo{})
	_, err := uc.Execute(context.Background(), application.CreatePassengerInput{
		TenantID: tenantID, Name: "X", ClientID: uuid.New(), RouteID: &routeB, PickupPointID: &pickupID,
		ResidentialStreet: "R", ResidentialCity: "C", ResidentialState: "SP",
	})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "pickup_point_id", ve.Field)
}

func TestListPassengers_DelegatesToRepo(t *testing.T) {
	tenantID := uuid.New()
	pid := uuid.New()
	repo := newFakePassengerRepo()
	repo.byID[pid] = &domain.Passenger{ID: pid, TenantID: tenantID, Name: "Listed", Status: domain.PassengerStatusActive,
		ResidentialStreet: "R", ResidentialCity: "C", ResidentialState: "SP"}

	uc := application.NewListPassengersUseCase(repo)
	list, total, err := uc.Execute(context.Background(), domain.PassengerFilter{TenantID: tenantID})
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, list, 1)
}

func TestListPassengers_RepoError(t *testing.T) {
	repo := newFakePassengerRepo()
	repo.listErr = errors.New("db down")
	uc := application.NewListPassengersUseCase(repo)
	_, _, err := uc.Execute(context.Background(), domain.PassengerFilter{TenantID: uuid.New()})
	require.Error(t, err)
}

func TestGetPassenger_Success(t *testing.T) {
	tenantID := uuid.New()
	pid := uuid.New()
	uid := uuid.New()
	repo := newFakePassengerRepo()
	repo.byID[pid] = &domain.Passenger{ID: pid, TenantID: tenantID, UserID: uid, Name: "G", Status: domain.PassengerStatusActive,
		ResidentialStreet: "R", ResidentialCity: "C", ResidentialState: "SP"}

	uc := application.NewGetPassengerUseCase(repo, fakeActivationReader{pending: true})
	out, err := uc.Execute(context.Background(), tenantID, pid)
	require.NoError(t, err)
	assert.Equal(t, "G", out.Passenger.Name)
	assert.True(t, out.HasPendingActivation)
}

func TestGetPassenger_NotFound(t *testing.T) {
	uc := application.NewGetPassengerUseCase(newFakePassengerRepo(), fakeActivationReader{})
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New())
	var nfe *domain.PassengerNotFoundError
	require.ErrorAs(t, err, &nfe)
}

func TestGetPassenger_ActivationReaderError(t *testing.T) {
	tenantID := uuid.New()
	pid := uuid.New()
	repo := newFakePassengerRepo()
	repo.byID[pid] = &domain.Passenger{ID: pid, TenantID: tenantID, UserID: uuid.New(), Name: "G", Status: domain.PassengerStatusActive,
		ResidentialStreet: "R", ResidentialCity: "C", ResidentialState: "SP"}
	uc := application.NewGetPassengerUseCase(repo, fakeActivationReader{err: errors.New("activation fail")})
	_, err := uc.Execute(context.Background(), tenantID, pid)
	require.Error(t, err)
}

func TestUpdatePassenger_NotFound(t *testing.T) {
	name := "New"
	uc := application.NewUpdatePassengerUseCase(newFakePassengerRepo())
	_, err := uc.Execute(context.Background(), application.UpdatePassengerInput{
		TenantID: uuid.New(), ID: uuid.New(), Name: &name,
	})
	var nfe *domain.PassengerNotFoundError
	require.ErrorAs(t, err, &nfe)
}

func TestUpdatePassenger_EmptyName(t *testing.T) {
	tenantID := uuid.New()
	pid := uuid.New()
	repo := newFakePassengerRepo()
	repo.byID[pid] = &domain.Passenger{ID: pid, TenantID: tenantID, Name: "Old", Status: domain.PassengerStatusActive,
		ResidentialStreet: "R", ResidentialCity: "C", ResidentialState: "SP"}
	empty := "  "
	uc := application.NewUpdatePassengerUseCase(repo)
	_, err := uc.Execute(context.Background(), application.UpdatePassengerInput{
		TenantID: tenantID, ID: pid, Name: &empty,
	})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
}

func TestUpdatePassenger_HappyPath(t *testing.T) {
	tenantID := uuid.New()
	pid := uuid.New()
	repo := newFakePassengerRepo()
	repo.byID[pid] = &domain.Passenger{ID: pid, TenantID: tenantID, Name: "Old", Status: domain.PassengerStatusActive,
		ResidentialStreet: "R", ResidentialCity: "C", ResidentialState: "SP"}
	name := "Updated"
	uc := application.NewUpdatePassengerUseCase(repo)
	out, err := uc.Execute(context.Background(), application.UpdatePassengerInput{
		TenantID: tenantID, ID: pid, Name: &name,
	})
	require.NoError(t, err)
	assert.Equal(t, "Updated", out.Name)
}

func TestUpdatePassenger_InvalidGeocodeQuality(t *testing.T) {
	tenantID := uuid.New()
	pid := uuid.New()
	repo := newFakePassengerRepo()
	repo.byID[pid] = &domain.Passenger{ID: pid, TenantID: tenantID, Name: "P", Status: domain.PassengerStatusActive,
		ResidentialStreet: "R", ResidentialCity: "C", ResidentialState: "SP", GeocodeQuality: domain.GeocodeNone}
	bad := domain.GeocodeQuality("bogus")
	uc := application.NewUpdatePassengerUseCase(repo)
	_, err := uc.Execute(context.Background(), application.UpdatePassengerInput{
		TenantID: tenantID, ID: pid, GeocodeQuality: &bad,
	})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
}

func TestUpdatePassenger_RepoUpdateError(t *testing.T) {
	tenantID := uuid.New()
	pid := uuid.New()
	repo := newFakePassengerRepo()
	repo.byID[pid] = &domain.Passenger{ID: pid, TenantID: tenantID, Name: "P", Status: domain.PassengerStatusActive,
		ResidentialStreet: "R", ResidentialCity: "C", ResidentialState: "SP"}
	repo.updateErr = &domain.DuplicatePassengerDocumentError{}
	uc := application.NewUpdatePassengerUseCase(repo)
	_, err := uc.Execute(context.Background(), application.UpdatePassengerInput{
		TenantID: tenantID, ID: pid,
	})
	var dupErr *domain.DuplicatePassengerDocumentError
	require.ErrorAs(t, err, &dupErr)
}

func TestValidateResidentialCoords(t *testing.T) {
	lat := 91.0
	lng := 0.0
	tenantID := uuid.New()
	pid := uuid.New()
	repo := newFakePassengerRepo()
	repo.byID[pid] = &domain.Passenger{ID: pid, TenantID: tenantID, Name: "P", Status: domain.PassengerStatusActive,
		ResidentialStreet: "R", ResidentialCity: "C", ResidentialState: "SP"}
	uc := application.NewUpdatePassengerUseCase(repo)
	_, err := uc.Execute(context.Background(), application.UpdatePassengerInput{
		TenantID: tenantID, ID: pid, ResidentialLat: &lat, ResidentialLng: &lng,
	})
	require.Error(t, err)

	lngOnly := 10.0
	_, err = uc.Execute(context.Background(), application.UpdatePassengerInput{
		TenantID: tenantID, ID: pid, ResidentialLng: &lngOnly,
	})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "residential_lat", ve.Field)
}

func TestCreatePassenger_MissingResidentialStreet(t *testing.T) {
	uc := application.NewCreatePassengerUseCase(newFakePassengerRepo(), &fakePickupRepo{}, &fakeRouteReader{}, &fakeVehicleReader{}, &fakeTxRepo{})
	_, err := uc.Execute(context.Background(), application.CreatePassengerInput{
		TenantID: uuid.New(), Name: "X", ClientID: uuid.New(),
		ResidentialCity: "C", ResidentialState: "SP",
	})
	require.Error(t, err)
}

func TestCreatePassenger_InvalidGeocodeQuality(t *testing.T) {
	bad := domain.GeocodeQuality("nope")
	uc := application.NewCreatePassengerUseCase(newFakePassengerRepo(), &fakePickupRepo{}, &fakeRouteReader{}, &fakeVehicleReader{}, &fakeTxRepo{})
	_, err := uc.Execute(context.Background(), application.CreatePassengerInput{
		TenantID: uuid.New(), Name: "X", ClientID: uuid.New(),
		ResidentialStreet: "R", ResidentialCity: "C", ResidentialState: "SP",
		GeocodeQuality: &bad,
	})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
}

func TestPatchPassengerStatus_DeactivateError(t *testing.T) {
	tenantID := uuid.New()
	pid := uuid.New()
	repo := newFakePassengerRepo()
	repo.byID[pid] = &domain.Passenger{ID: pid, TenantID: tenantID, Status: domain.PassengerStatusActive}
	tx := &fakeTxRepo{deactivateErr: errors.New("cascade fail")}
	uc := application.NewPatchPassengerStatusUseCase(repo, tx)
	_, err := uc.Execute(context.Background(), tenantID, pid, domain.PassengerStatusInactive)
	require.Error(t, err)
}

func TestCreatePassenger_RouteNotFound(t *testing.T) {
	tenantID := uuid.New()
	clientID := uuid.New()
	pickupID := uuid.New()
	routeID := uuid.New()
	ppRepo := &fakePickupRepo{byID: map[uuid.UUID]*domain.PickupPoint{
		pickupID: {ID: pickupID, TenantID: tenantID, RouteID: routeID},
	}}
	uc := application.NewCreatePassengerUseCase(newFakePassengerRepo(), ppRepo, &fakeRouteReader{err: &domain.RouteNotFoundError{}}, &fakeVehicleReader{}, &fakeTxRepo{})
	_, err := uc.Execute(context.Background(), application.CreatePassengerInput{
		TenantID: tenantID, Name: "X", ClientID: clientID, PickupPointID: &pickupID,
		ResidentialStreet: "R", ResidentialCity: "C", ResidentialState: "SP",
	})
	var nfe *domain.RouteNotFoundError
	require.ErrorAs(t, err, &nfe)
}

func TestRegenerateActivation_TxError(t *testing.T) {
	tenantID := uuid.New()
	pid := uuid.New()
	uid := uuid.New()
	repo := newFakePassengerRepo()
	repo.byID[pid] = &domain.Passenger{ID: pid, TenantID: tenantID, UserID: uid}
	tx := &fakeTxRepo{regenerateErr: errors.New("tx fail")}
	uc := application.NewRegenerateActivationUseCase(repo, tx)
	_, err := uc.Execute(context.Background(), tenantID, pid)
	require.Error(t, err)
}

func TestUpdatePassenger_ClearsDocument(t *testing.T) {
	tenantID := uuid.New()
	pid := uuid.New()
	doc := "123"
	repo := newFakePassengerRepo()
	repo.byID[pid] = &domain.Passenger{ID: pid, TenantID: tenantID, Name: "P", Document: &doc, Status: domain.PassengerStatusActive,
		ResidentialStreet: "R", ResidentialCity: "C", ResidentialState: "SP"}
	empty := ""
	uc := application.NewUpdatePassengerUseCase(repo)
	out, err := uc.Execute(context.Background(), application.UpdatePassengerInput{
		TenantID: tenantID, ID: pid, Document: &empty,
	})
	require.NoError(t, err)
	assert.Nil(t, out.Document)
}

func TestPatchPassengerStatus_ActivateUpdateError(t *testing.T) {
	tenantID := uuid.New()
	pid := uuid.New()
	repo := newFakePassengerRepo()
	repo.byID[pid] = &domain.Passenger{ID: pid, TenantID: tenantID, Status: domain.PassengerStatusInactive}
	repo.updateErr = errors.New("status fail")
	uc := application.NewPatchPassengerStatusUseCase(repo, &fakeTxRepo{})
	_, err := uc.Execute(context.Background(), tenantID, pid, domain.PassengerStatusActive)
	require.Error(t, err)
}
