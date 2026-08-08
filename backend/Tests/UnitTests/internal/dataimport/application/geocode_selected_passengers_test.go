package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/dataimport/application"
	passengerapp "github.com/FlavioVilaca/tracking/internal/passenger/application"
	passengerdomain "github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

type geocodePassengerRepo struct {
	passenger *passengerdomain.Passenger
	getErr    error
}

func (r *geocodePassengerRepo) Create(context.Context, *passengerdomain.Passenger) error { return nil }
func (r *geocodePassengerRepo) GetByID(_ context.Context, _, id uuid.UUID) (*passengerdomain.Passenger, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}
	if r.passenger != nil && r.passenger.ID == id {
		return r.passenger, nil
	}
	return nil, &passengerdomain.PassengerNotFoundError{}
}
func (r *geocodePassengerRepo) GetByUserID(context.Context, uuid.UUID, uuid.UUID) (*passengerdomain.Passenger, error) {
	return nil, nil
}
func (r *geocodePassengerRepo) List(context.Context, passengerdomain.PassengerFilter) ([]passengerdomain.Passenger, int, error) {
	return nil, 0, nil
}
func (r *geocodePassengerRepo) Update(context.Context, *passengerdomain.Passenger) error { return nil }
func (r *geocodePassengerRepo) UpdateStatus(context.Context, uuid.UUID, uuid.UUID, passengerdomain.PassengerStatus) error {
	return nil
}
func (r *geocodePassengerRepo) UpdatePickupPoint(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return nil
}
func (r *geocodePassengerRepo) UpdateRouteAndPickup(context.Context, uuid.UUID, uuid.UUID, *uuid.UUID, *uuid.UUID) error {
	return nil
}
func (r *geocodePassengerRepo) ClearPickupPoint(context.Context, uuid.UUID, uuid.UUID) error { return nil }
func (r *geocodePassengerRepo) CountActiveAtPickupPoint(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 0, nil
}
func (r *geocodePassengerRepo) CountActiveOnRoute(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 0, nil
}
func (r *geocodePassengerRepo) CountPassengersLinkedToPickupPoint(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 0, nil
}
func (r *geocodePassengerRepo) ExistsActivePassengerWithDocumentDigits(context.Context, uuid.UUID, string) (bool, error) {
	return false, nil
}

type geocoderOK struct{}

func (geocoderOK) Geocode(context.Context, passengerdomain.AddressQuery) (passengerdomain.GeocodeResult, error) {
	return passengerdomain.GeocodeResult{Lat: -3.1, Lng: -60.0}, nil
}

type geocoderFail struct{}

func (geocoderFail) Geocode(context.Context, passengerdomain.AddressQuery) (passengerdomain.GeocodeResult, error) {
	return passengerdomain.GeocodeResult{}, errors.New("geocode failed")
}

func TestGeocodeSelectedPassengers_Success(t *testing.T) {
	tenantID := uuid.New()
	passengerID := uuid.New()
	repo := &geocodePassengerRepo{passenger: &passengerdomain.Passenger{
		ID: passengerID, TenantID: tenantID,
		ResidentialStreet: "Rua A", ResidentialCity: "Manaus", ResidentialState: "AM",
	}}
	updateUC := passengerapp.NewUpdatePassengerUseCase(repo)
	uc := application.NewGeocodeSelectedPassengersUseCase(repo, updateUC, geocoderOK{})

	out, err := uc.Execute(context.Background(), application.GeocodeSelectedPassengersInput{
		TenantID: tenantID, PassengerIDs: []uuid.UUID{passengerID},
	})
	require.NoError(t, err)
	require.Len(t, out.Results, 1)
	assert.True(t, out.Results[0].Success)
}

func TestGeocodeSelectedPassengers_GeocodeError(t *testing.T) {
	tenantID := uuid.New()
	passengerID := uuid.New()
	repo := &geocodePassengerRepo{passenger: &passengerdomain.Passenger{
		ID: passengerID, TenantID: tenantID,
		ResidentialStreet: "Rua A", ResidentialCity: "Manaus", ResidentialState: "AM",
	}}
	updateUC := passengerapp.NewUpdatePassengerUseCase(repo)
	uc := application.NewGeocodeSelectedPassengersUseCase(repo, updateUC, geocoderFail{})

	out, err := uc.Execute(context.Background(), application.GeocodeSelectedPassengersInput{
		TenantID: tenantID, PassengerIDs: []uuid.UUID{passengerID},
	})
	require.NoError(t, err)
	require.False(t, out.Results[0].Success)
	require.NotNil(t, out.Results[0].Error)
}

func TestGeocodeSelectedPassengers_GetByIDError(t *testing.T) {
	tenantID := uuid.New()
	repo := &geocodePassengerRepo{getErr: errors.New("db down")}
	uc := application.NewGeocodeSelectedPassengersUseCase(repo, nil, geocoderOK{})

	out, err := uc.Execute(context.Background(), application.GeocodeSelectedPassengersInput{
		TenantID: tenantID, PassengerIDs: []uuid.UUID{uuid.New()},
	})
	require.NoError(t, err)
	require.False(t, out.Results[0].Success)
}

func TestGeocodeSelectedPassengers_TooManyIDs(t *testing.T) {
	uc := application.NewGeocodeSelectedPassengersUseCase(nil, nil, geocoderOK{})
	ids := make([]uuid.UUID, 201)
	_, err := uc.Execute(context.Background(), application.GeocodeSelectedPassengersInput{
		TenantID: uuid.New(), PassengerIDs: ids,
	})
	require.Error(t, err)
}
