package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// MovePickupPointUseCase assigns another pickup_point (passenger.update).
type MovePickupPointUseCase struct {
	passengerRepo domain.PassengerRepository
	pickupRepo    domain.PickupPointRepository
	routeReader   domain.RouteReader
	vehicleReader domain.VehicleReader
	routeMover    PassengerRouteMover
}

func NewMovePickupPointUseCase(
	passengerRepo domain.PassengerRepository,
	pickupRepo domain.PickupPointRepository,
	routeReader domain.RouteReader,
	vehicleReader domain.VehicleReader,
	routeMover PassengerRouteMover,
) *MovePickupPointUseCase {
	return &MovePickupPointUseCase{
		passengerRepo: passengerRepo, pickupRepo: pickupRepo, routeReader: routeReader, vehicleReader: vehicleReader, routeMover: routeMover,
	}
}

func (uc *MovePickupPointUseCase) Execute(ctx context.Context, tenantID, passengerID, newPickupID uuid.UUID) (*domain.Passenger, error) {
	p, err := uc.passengerRepo.GetByID(ctx, tenantID, passengerID)
	if err != nil {
		return nil, err
	}
	if p.Status != domain.PassengerStatusActive {
		return nil, &domain.ValidationError{Field: "status", Rule: "invalid", Message: "passenger must be active to move pickup"}
	}
	pp, err := uc.pickupRepo.GetByID(ctx, tenantID, newPickupID)
	if err != nil {
		return nil, err
	}
	routeClient, vehicleID, err := uc.routeReader.GetRouteForPassengerValidation(ctx, tenantID, pp.RouteID)
	if err != nil {
		return nil, err
	}
	if routeClient != p.ClientID {
		return nil, &domain.ClientMismatchError{}
	}
	sameRoute := p.RouteID != nil && *p.RouteID == pp.RouteID
	if !sameRoute {
		n, err := uc.passengerRepo.CountActiveOnRoute(ctx, tenantID, pp.RouteID)
		if err != nil {
			return nil, err
		}
		cap, err := uc.vehicleReader.GetPassengerCapacity(ctx, tenantID, vehicleID)
		if err != nil {
			return nil, err
		}
		if n+1 > cap {
			return nil, &domain.CapacityExceededError{Capacity: cap, Passengers: n + 1}
		}
	}
	pickupID := newPickupID
	if err := uc.routeMover.MovePassengerToRoute(ctx, tenantID, passengerID, pp.RouteID, &pickupID); err != nil {
		return nil, err
	}
	return uc.passengerRepo.GetByID(ctx, tenantID, passengerID)
}
