package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// PassengerRouteMover moves passengers between routes atomically.
type PassengerRouteMover interface {
	MovePassengerToRoute(ctx context.Context, tenantID, passengerID, targetRouteID uuid.UUID, pickupPointID *uuid.UUID) error
}

// MovePassengerToRouteUseCase assigns passenger to a route (optional pickup) and marks destination for re-approval (RN-07.13).
type MovePassengerToRouteUseCase struct {
	passengerRepo domain.PassengerRepository
	pickupRepo    domain.PickupPointRepository
	routeReader   domain.RouteReader
	vehicleReader domain.VehicleReader
	routeApproval domain.RouteApprovalMarker
	routeMover    PassengerRouteMover
}

// NewMovePassengerToRouteUseCase constructs the use case.
func NewMovePassengerToRouteUseCase(
	passengerRepo domain.PassengerRepository,
	pickupRepo domain.PickupPointRepository,
	routeReader domain.RouteReader,
	vehicleReader domain.VehicleReader,
	routeApproval domain.RouteApprovalMarker,
	routeMover PassengerRouteMover,
) *MovePassengerToRouteUseCase {
	return &MovePassengerToRouteUseCase{
		passengerRepo: passengerRepo,
		pickupRepo:    pickupRepo,
		routeReader:   routeReader,
		vehicleReader: vehicleReader,
		routeApproval: routeApproval,
		routeMover:    routeMover,
	}
}

type MovePassengerToRouteInput struct {
	TenantID      uuid.UUID
	PassengerID   uuid.UUID
	TargetRouteID uuid.UUID
	PickupPointID *uuid.UUID
}

func (uc *MovePassengerToRouteUseCase) Execute(ctx context.Context, in MovePassengerToRouteInput) (*domain.Passenger, error) {
	p, err := uc.passengerRepo.GetByID(ctx, in.TenantID, in.PassengerID)
	if err != nil {
		return nil, err
	}
	if p.Status != domain.PassengerStatusActive {
		return nil, &domain.ValidationError{Field: "status", Rule: "invalid", Message: "passenger must be active"}
	}
	if in.PickupPointID != nil {
		pp, err := uc.pickupRepo.GetByID(ctx, in.TenantID, *in.PickupPointID)
		if err != nil {
			return nil, err
		}
		if pp.RouteID != in.TargetRouteID {
			return nil, &domain.ValidationError{Field: "pickup_point_id", Rule: "route_mismatch", Message: "pickup point does not belong to target route"}
		}
	}
	routeClient, vehicleID, err := uc.routeReader.GetRouteForPassengerValidation(ctx, in.TenantID, in.TargetRouteID)
	if err != nil {
		return nil, err
	}
	if routeClient != p.ClientID {
		return nil, &domain.ClientMismatchError{}
	}
	n, err := uc.passengerRepo.CountActiveOnRoute(ctx, in.TenantID, in.TargetRouteID)
	if err != nil {
		return nil, err
	}
	cap, err := uc.vehicleReader.GetPassengerCapacity(ctx, in.TenantID, vehicleID)
	if err != nil {
		return nil, err
	}
	alreadyOnTarget := p.RouteID != nil && *p.RouteID == in.TargetRouteID
	if !alreadyOnTarget && n+1 > cap {
		return nil, &domain.CapacityExceededError{Capacity: cap, Passengers: n + 1}
	}
	if err := uc.routeMover.MovePassengerToRoute(ctx, in.TenantID, in.PassengerID, in.TargetRouteID, in.PickupPointID); err != nil {
		return nil, err
	}
	if err := uc.routeApproval.MarkRouteAwaitingApproval(ctx, in.TenantID, in.TargetRouteID); err != nil {
		return nil, err
	}
	if p.RouteID != nil && *p.RouteID != in.TargetRouteID {
		_ = uc.routeApproval.MarkRouteAwaitingApproval(ctx, in.TenantID, *p.RouteID)
	}
	return uc.passengerRepo.GetByID(ctx, in.TenantID, in.PassengerID)
}
