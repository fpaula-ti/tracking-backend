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

// fakeTxRepo is an in-memory double of domain.PassengerTxRepository.
// The refactor (A7 / 07.1) now lets us exercise the use cases without pgx.
type fakeTxRepo struct {
	createCalls     []domain.CreatePassengerTxInput
	deactivateCalls []uuid.UUID
	regenerateCalls []regenCall
	createErr       error
	deactivateErr   error
	regenerateErr   error
	nextUserID      uuid.UUID
	nextPassengerID uuid.UUID
}

type regenCall struct {
	TenantID uuid.UUID
	UserID   uuid.UUID
	Hash     string
}

func (f *fakeTxRepo) CreatePassenger(_ context.Context, in domain.CreatePassengerTxInput) (*domain.CreatePassengerTxResult, error) {
	f.createCalls = append(f.createCalls, in)
	if f.createErr != nil {
		return nil, f.createErr
	}
	return &domain.CreatePassengerTxResult{UserID: f.nextUserID, PassengerID: f.nextPassengerID}, nil
}
func (f *fakeTxRepo) DeactivatePassengerCascade(_ context.Context, _, passengerID uuid.UUID) error {
	f.deactivateCalls = append(f.deactivateCalls, passengerID)
	return f.deactivateErr
}
func (f *fakeTxRepo) RegenerateActivationCode(_ context.Context, tenantID, userID uuid.UUID, codeHash string) error {
	f.regenerateCalls = append(f.regenerateCalls, regenCall{TenantID: tenantID, UserID: userID, Hash: codeHash})
	return f.regenerateErr
}

type fakePassengerRepo struct {
	byID         map[uuid.UUID]*domain.Passenger
	countByRoute map[uuid.UUID]int
	updateStatus map[uuid.UUID]domain.PassengerStatus
	updateErr    error
	getErr       error
	listErr      error
}

func newFakePassengerRepo() *fakePassengerRepo {
	return &fakePassengerRepo{
		byID:         map[uuid.UUID]*domain.Passenger{},
		countByRoute: map[uuid.UUID]int{},
		updateStatus: map[uuid.UUID]domain.PassengerStatus{},
	}
}

func (f *fakePassengerRepo) Create(context.Context, *domain.Passenger) error { return nil }
func (f *fakePassengerRepo) GetByID(_ context.Context, _, id uuid.UUID) (*domain.Passenger, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	p, ok := f.byID[id]
	if !ok {
		return nil, &domain.PassengerNotFoundError{}
	}
	return p, nil
}
func (f *fakePassengerRepo) GetByUserID(context.Context, uuid.UUID, uuid.UUID) (*domain.Passenger, error) {
	return nil, nil
}
func (f *fakePassengerRepo) List(_ context.Context, filter domain.PassengerFilter) ([]domain.Passenger, int, error) {
	if f.listErr != nil {
		return nil, 0, f.listErr
	}
	var out []domain.Passenger
	for _, p := range f.byID {
		if p.TenantID == filter.TenantID {
			out = append(out, *p)
		}
	}
	return out, len(out), nil
}
func (f *fakePassengerRepo) Update(_ context.Context, p *domain.Passenger) error {
	if f.updateErr != nil {
		return f.updateErr
	}
	f.byID[p.ID] = p
	return nil
}
func (f *fakePassengerRepo) UpdateStatus(_ context.Context, _, id uuid.UUID, s domain.PassengerStatus) error {
	if f.updateErr != nil {
		return f.updateErr
	}
	f.updateStatus[id] = s
	if p := f.byID[id]; p != nil {
		p.Status = s
	}
	return nil
}
func (f *fakePassengerRepo) UpdatePickupPoint(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return nil
}
func (f *fakePassengerRepo) UpdateRouteAndPickup(context.Context, uuid.UUID, uuid.UUID, *uuid.UUID, *uuid.UUID) error {
	return nil
}
func (f *fakePassengerRepo) ClearPickupPoint(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}
func (f *fakePassengerRepo) CountActiveAtPickupPoint(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 0, nil
}
func (f *fakePassengerRepo) CountActiveOnRoute(_ context.Context, _, routeID uuid.UUID) (int, error) {
	return f.countByRoute[routeID], nil
}
func (f *fakePassengerRepo) CountPassengersLinkedToPickupPoint(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 0, nil
}

func (f *fakePassengerRepo) ExistsActivePassengerWithDocumentDigits(context.Context, uuid.UUID, string) (bool, error) {
	return false, nil
}

type fakePickupRepo struct {
	byID map[uuid.UUID]*domain.PickupPoint
}

func (f *fakePickupRepo) Create(context.Context, *domain.PickupPoint) error { return nil }
func (f *fakePickupRepo) GetByID(_ context.Context, _, id uuid.UUID) (*domain.PickupPoint, error) {
	p, ok := f.byID[id]
	if !ok {
		return nil, &domain.PickupPointNotFoundError{}
	}
	return p, nil
}
func (f *fakePickupRepo) ListByRoute(_ context.Context, _, routeID uuid.UUID) ([]domain.PickupPoint, error) {
	var out []domain.PickupPoint
	for _, p := range f.byID {
		if p.RouteID == routeID {
			out = append(out, *p)
		}
	}
	return out, nil
}
func (f *fakePickupRepo) Update(context.Context, *domain.PickupPoint) error { return nil }
func (f *fakePickupRepo) BulkUpdateSequenceOrder(context.Context, []domain.SequenceOrderUpdate) error {
	return nil
}
func (f *fakePickupRepo) MaxSequenceOrder(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 0, nil
}
func (f *fakePickupRepo) Delete(context.Context, uuid.UUID, uuid.UUID) error { return nil }

type fakeRouteReader struct {
	clientID  uuid.UUID
	vehicleID uuid.UUID
	err       error
}

func (f *fakeRouteReader) GetRouteForPassengerValidation(context.Context, uuid.UUID, uuid.UUID) (uuid.UUID, uuid.UUID, error) {
	return f.clientID, f.vehicleID, f.err
}

func (f *fakeRouteReader) GetRoutePickupAnchorContext(context.Context, uuid.UUID, uuid.UUID) (*domain.RoutePickupAnchorContext, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &domain.RoutePickupAnchorContext{
		ClientID:  f.clientID,
		VehicleID: f.vehicleID,
		ClientLat: -23.5,
		ClientLng: -46.6,
	}, nil
}

type fakeVehicleReader struct {
	capacity int
}

func (f *fakeVehicleReader) GetPassengerCapacity(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return f.capacity, nil
}

func TestCreatePassenger_DelegatesToTxRepo(t *testing.T) {
	tenantID := uuid.New()
	clientID := uuid.New()
	routeID := uuid.New()
	pickupID := uuid.New()
	vehicleID := uuid.New()

	tx := &fakeTxRepo{nextUserID: uuid.New(), nextPassengerID: uuid.New()}
	prepo := newFakePassengerRepo()
	ppRepo := &fakePickupRepo{byID: map[uuid.UUID]*domain.PickupPoint{
		pickupID: {ID: pickupID, TenantID: tenantID, RouteID: routeID},
	}}
	rr := &fakeRouteReader{clientID: clientID, vehicleID: vehicleID}
	vr := &fakeVehicleReader{capacity: 5}

	uc := application.NewCreatePassengerUseCase(prepo, ppRepo, rr, vr, tx)
	out, err := uc.Execute(context.Background(), application.CreatePassengerInput{
		TenantID: tenantID, Name: "João", ClientID: clientID, PickupPointID: &pickupID,
		ResidentialStreet: "Rua A", ResidentialCity: "City", ResidentialState: "SP",
	})
	require.NoError(t, err)
	require.NotNil(t, out)
	assert.NotEmpty(t, out.ActivationCode)
	require.Len(t, tx.createCalls, 1)
	assert.Equal(t, "João", tx.createCalls[0].Name)
	assert.NotEmpty(t, tx.createCalls[0].ActivationCodeHash)
	assert.NotEmpty(t, tx.createCalls[0].Email)
}

func TestCreatePassenger_ClientMismatchPropagates(t *testing.T) {
	tenantID := uuid.New()
	pickupID := uuid.New()
	tx := &fakeTxRepo{}
	ppRepo := &fakePickupRepo{byID: map[uuid.UUID]*domain.PickupPoint{
		pickupID: {ID: pickupID, TenantID: tenantID, RouteID: uuid.New()},
	}}
	rr := &fakeRouteReader{clientID: uuid.New(), vehicleID: uuid.New()}
	uc := application.NewCreatePassengerUseCase(newFakePassengerRepo(), ppRepo, rr, &fakeVehicleReader{capacity: 5}, tx)

	_, err := uc.Execute(context.Background(), application.CreatePassengerInput{
		TenantID: tenantID, Name: "X", ClientID: uuid.New(), PickupPointID: &pickupID,
		ResidentialStreet: "R", ResidentialCity: "C", ResidentialState: "SP",
	})
	var cm *domain.ClientMismatchError
	require.ErrorAs(t, err, &cm)
	assert.Empty(t, tx.createCalls, "tx repo must not be hit when validation fails")
}

func TestCreatePassenger_Bag_NoPickupInTx(t *testing.T) {
	tenantID := uuid.New()
	clientID := uuid.New()
	tx := &fakeTxRepo{nextUserID: uuid.New(), nextPassengerID: uuid.New()}
	prepo := newFakePassengerRepo()
	ppRepo := &fakePickupRepo{byID: map[uuid.UUID]*domain.PickupPoint{}}
	rr := &fakeRouteReader{clientID: clientID, vehicleID: uuid.New()}
	vr := &fakeVehicleReader{capacity: 5}

	uc := application.NewCreatePassengerUseCase(prepo, ppRepo, rr, vr, tx)
	out, err := uc.Execute(context.Background(), application.CreatePassengerInput{
		TenantID: tenantID, Name: "Bolsa", ClientID: clientID, PickupPointID: nil,
		ResidentialStreet: "Rua A", ResidentialCity: "City", ResidentialState: "SP",
	})
	require.NoError(t, err)
	require.NotNil(t, out)
	require.Len(t, tx.createCalls, 1)
	assert.Nil(t, tx.createCalls[0].PickupPointID)
}

func TestPatchPassengerStatus_InactiveCallsCascade(t *testing.T) {
	tenantID := uuid.New()
	pid := uuid.New()
	repo := newFakePassengerRepo()
	repo.byID[pid] = &domain.Passenger{ID: pid, TenantID: tenantID, Status: domain.PassengerStatusInactive}
	tx := &fakeTxRepo{}

	uc := application.NewPatchPassengerStatusUseCase(repo, tx)
	p, err := uc.Execute(context.Background(), tenantID, pid, domain.PassengerStatusInactive)
	require.NoError(t, err)
	require.NotNil(t, p)
	require.Len(t, tx.deactivateCalls, 1)
	assert.Equal(t, pid, tx.deactivateCalls[0])
	assert.Empty(t, repo.updateStatus, "inactive path must not go through UpdateStatus")
}

func TestPatchPassengerStatus_ActiveUsesRepoUpdate(t *testing.T) {
	tenantID := uuid.New()
	pid := uuid.New()
	repo := newFakePassengerRepo()
	repo.byID[pid] = &domain.Passenger{ID: pid, TenantID: tenantID, Status: domain.PassengerStatusInactive}
	tx := &fakeTxRepo{}

	uc := application.NewPatchPassengerStatusUseCase(repo, tx)
	_, err := uc.Execute(context.Background(), tenantID, pid, domain.PassengerStatusActive)
	require.NoError(t, err)
	assert.Empty(t, tx.deactivateCalls)
	assert.Equal(t, domain.PassengerStatusActive, repo.updateStatus[pid])
}

func TestPatchPassengerStatus_InvalidEnum(t *testing.T) {
	repo := newFakePassengerRepo()
	tx := &fakeTxRepo{}
	uc := application.NewPatchPassengerStatusUseCase(repo, tx)
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), domain.PassengerStatus("bogus"))
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Empty(t, tx.deactivateCalls)
}

func TestRegenerateActivation_DelegatesToTxRepo(t *testing.T) {
	tenantID := uuid.New()
	pid := uuid.New()
	uid := uuid.New()
	repo := newFakePassengerRepo()
	repo.byID[pid] = &domain.Passenger{ID: pid, TenantID: tenantID, UserID: uid}
	tx := &fakeTxRepo{}

	uc := application.NewRegenerateActivationUseCase(repo, tx)
	out, err := uc.Execute(context.Background(), tenantID, pid)
	require.NoError(t, err)
	require.NotEmpty(t, out.ActivationCode)
	require.Len(t, tx.regenerateCalls, 1)
	assert.Equal(t, uid, tx.regenerateCalls[0].UserID)
	assert.Equal(t, tenantID, tx.regenerateCalls[0].TenantID)
	assert.NotEmpty(t, tx.regenerateCalls[0].Hash)
	assert.NotEqual(t, out.ActivationCode, tx.regenerateCalls[0].Hash, "hash must not equal raw code")
}

func TestRegenerateActivation_PassengerMissing(t *testing.T) {
	repo := newFakePassengerRepo()
	repo.getErr = errors.New("boom")
	tx := &fakeTxRepo{}
	uc := application.NewRegenerateActivationUseCase(repo, tx)
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New())
	require.Error(t, err)
	assert.Empty(t, tx.regenerateCalls)
}
