package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

type routeStatusPassengerStub struct {
	p *domain.Passenger
}

func (s routeStatusPassengerStub) Create(context.Context, *domain.Passenger) error { return nil }
func (s routeStatusPassengerStub) GetByID(context.Context, uuid.UUID, uuid.UUID) (*domain.Passenger, error) {
	return nil, nil
}
func (s routeStatusPassengerStub) GetByUserID(context.Context, uuid.UUID, uuid.UUID) (*domain.Passenger, error) {
	return s.p, nil
}
func (s routeStatusPassengerStub) List(context.Context, domain.PassengerFilter) ([]domain.Passenger, int, error) {
	return nil, 0, nil
}
func (s routeStatusPassengerStub) Update(context.Context, *domain.Passenger) error { return nil }
func (s routeStatusPassengerStub) UpdateStatus(context.Context, uuid.UUID, uuid.UUID, domain.PassengerStatus) error {
	return nil
}
func (s routeStatusPassengerStub) UpdatePickupPoint(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return nil
}
func (s routeStatusPassengerStub) UpdateRouteAndPickup(context.Context, uuid.UUID, uuid.UUID, *uuid.UUID, *uuid.UUID) error {
	return nil
}
func (s routeStatusPassengerStub) ClearPickupPoint(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}
func (s routeStatusPassengerStub) CountActiveAtPickupPoint(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 0, nil
}
func (s routeStatusPassengerStub) CountActiveOnRoute(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 0, nil
}
func (s routeStatusPassengerStub) CountPassengersLinkedToPickupPoint(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 0, nil
}
func (s routeStatusPassengerStub) ExistsActivePassengerWithDocumentDigits(context.Context, uuid.UUID, string) (bool, error) {
	return false, nil
}

type routeStatusPickupStub struct {
	pp *domain.PickupPoint
}

func (s routeStatusPickupStub) Create(context.Context, *domain.PickupPoint) error { return nil }
func (s routeStatusPickupStub) GetByID(context.Context, uuid.UUID, uuid.UUID) (*domain.PickupPoint, error) {
	return s.pp, nil
}
func (s routeStatusPickupStub) ListByRoute(context.Context, uuid.UUID, uuid.UUID) ([]domain.PickupPoint, error) {
	return nil, nil
}
func (s routeStatusPickupStub) Update(context.Context, *domain.PickupPoint) error { return nil }
func (s routeStatusPickupStub) BulkUpdateSequenceOrder(context.Context, []domain.SequenceOrderUpdate) error {
	return nil
}
func (s routeStatusPickupStub) MaxSequenceOrder(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 0, nil
}
func (s routeStatusPickupStub) Delete(context.Context, uuid.UUID, uuid.UUID) error { return nil }

type routeStatusExecStub struct {
	snap       *domain.RouteExecutionSnapshot
	collection string
}

func (s routeStatusExecStub) OperationalDateForTenant(context.Context, uuid.UUID) (string, error) {
	return "2026-05-21", nil
}
func (s routeStatusExecStub) GetActiveForRoute(context.Context, uuid.UUID, uuid.UUID, string) (*domain.RouteExecutionSnapshot, error) {
	return s.snap, nil
}
func (s routeStatusExecStub) GetPassengerCollectionStatus(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (string, error) {
	return s.collection, nil
}

type routeStatusPosStub struct {
	pos *domain.VehiclePositionSnapshot
}

func (s routeStatusPosStub) GetLastPosition(context.Context, uuid.UUID, uuid.UUID) (*domain.VehiclePositionSnapshot, error) {
	return s.pos, nil
}

func TestGetPassengerRouteStatusUseCase_inProgressWithETA(t *testing.T) {
	tid := uuid.New()
	uid := uuid.New()
	pid := uuid.New()
	rid := uuid.New()
	ppid := uuid.New()
	exID := uuid.New()
	vid := uuid.New()

	status := "in_progress"
	uc := NewGetPassengerRouteStatusUseCase(
		routeStatusPassengerStub{p: &domain.Passenger{
			ID: pid, TenantID: tid, UserID: uid, Status: domain.PassengerStatusActive,
			PickupPointID: &ppid, RouteID: &rid,
		}},
		routeStatusPickupStub{pp: &domain.PickupPoint{ID: ppid, Lat: -23.55, Lng: -46.63, ReferenceName: "Parada A"}},
		routeStatusExecStub{snap: &domain.RouteExecutionSnapshot{
			ID: exID, Status: status, Direction: "outbound", EffectiveVehicleID: vid,
		}, collection: "pending"},
		routeStatusPosStub{pos: &domain.VehiclePositionSnapshot{
			Lat: -23.56, Lng: -46.64, RecordedAt: time.Now().UTC(),
		}},
	)

	out, err := uc.Execute(context.Background(), tid, uid)
	require.NoError(t, err)
	assert.True(t, out.RouteActive)
	assert.Equal(t, status, *out.RouteExecutionStatus)
	assert.False(t, out.PositionStale)
	assert.NotNil(t, out.ETAMinutes)
	assert.Equal(t, "pending", out.CollectionStatus)
}

func TestGetPassengerRouteStatusUseCase_collectedNoETA(t *testing.T) {
	tid := uuid.New()
	uid := uuid.New()
	pid := uuid.New()
	rid := uuid.New()
	ppid := uuid.New()
	exID := uuid.New()
	vid := uuid.New()

	uc := NewGetPassengerRouteStatusUseCase(
		routeStatusPassengerStub{p: &domain.Passenger{
			ID: pid, TenantID: tid, UserID: uid, Status: domain.PassengerStatusActive,
			PickupPointID: &ppid, RouteID: &rid,
		}},
		routeStatusPickupStub{pp: &domain.PickupPoint{ID: ppid, Lat: -23.55, Lng: -46.63}},
		routeStatusExecStub{snap: &domain.RouteExecutionSnapshot{
			ID: exID, Status: "in_progress", Direction: "outbound", EffectiveVehicleID: vid,
		}, collection: "collected"},
		routeStatusPosStub{pos: &domain.VehiclePositionSnapshot{
			Lat: -23.56, Lng: -46.64, RecordedAt: time.Now().UTC(),
		}},
	)

	out, err := uc.Execute(context.Background(), tid, uid)
	require.NoError(t, err)
	assert.Nil(t, out.ETAMinutes)
	assert.Equal(t, "collected", out.CollectionStatus)
}
