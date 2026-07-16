package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// AssignPassengersUseCase performs manual fit of bag passengers into a route (RN-08.28).
type AssignPassengersUseCase struct {
	repo    domain.RouteRepository
	pass    domain.PassengerReader
	vehicle domain.VehicleReader
	binder  domain.ProposalPassengerBinder
}

// NewAssignPassengersUseCase constructs the use case.
func NewAssignPassengersUseCase(
	repo domain.RouteRepository,
	pass domain.PassengerReader,
	vehicle domain.VehicleReader,
	binder domain.ProposalPassengerBinder,
) *AssignPassengersUseCase {
	return &AssignPassengersUseCase{repo: repo, pass: pass, vehicle: vehicle, binder: binder}
}

// AssignPassengersInput is the HTTP body for POST /routes/{routeId}/assign-passengers.
type AssignPassengersInput struct {
	TenantID     uuid.UUID
	RouteID      uuid.UUID
	PassengerIDs []uuid.UUID
}

func (uc *AssignPassengersUseCase) Execute(ctx context.Context, in AssignPassengersInput) error {
	if len(in.PassengerIDs) == 0 {
		return &domain.NoPassengersSelectedError{}
	}
	rt, err := uc.repo.GetByID(ctx, in.TenantID, in.RouteID)
	if err != nil {
		return err
	}
	if rt == nil {
		return &domain.RouteNotFoundError{}
	}
	eligible, err := uc.pass.ListMotorEligiblePassengers(ctx, in.TenantID, rt.ClientID, in.PassengerIDs)
	if err != nil {
		return err
	}
	if len(eligible) == 0 {
		return &domain.NoGeocodedPassengersError{}
	}
	occupied, err := uc.pass.CountActivePassengersForRoute(ctx, in.TenantID, in.RouteID)
	if err != nil {
		return err
	}
	capacity, _, err := uc.vehicle.GetVehicleCapacityAndStatus(ctx, in.TenantID, rt.VehicleID)
	if err != nil {
		return err
	}
	if occupied+len(eligible) > capacity {
		return &domain.CapacityExceededError{Capacity: capacity, Passengers: occupied + len(eligible)}
	}
	groups := groupMotorPassengers(eligible)
	stops := make([]domain.ProposedPickupStop, len(groups))
	for i, g := range groups {
		stops[i] = domain.ProposedPickupStop{
			Seq:          i + 1,
			Lat:          g.lat,
			Lng:          g.lng,
			PassengerIDs: g.ids,
		}
	}
	return uc.binder.AssignPassengersToRoute(ctx, in.TenantID, in.RouteID, stops)
}

type coordGroup struct {
	lat, lng float64
	ids      []uuid.UUID
}

func groupMotorPassengers(ps []domain.MotorPassenger) []coordGroup {
	if len(ps) == 0 {
		return nil
	}
	const mergeM = 50.0
	var groups []coordGroup
	for _, p := range ps {
		placed := false
		for i := range groups {
			if haversineAssign(groups[i].lat, groups[i].lng, p.Lat, p.Lng) <= mergeM {
				groups[i].ids = append(groups[i].ids, p.ID)
				groups[i].lat = (groups[i].lat + p.Lat) / 2
				groups[i].lng = (groups[i].lng + p.Lng) / 2
				placed = true
				break
			}
		}
		if !placed {
			groups = append(groups, coordGroup{lat: p.Lat, lng: p.Lng, ids: []uuid.UUID{p.ID}})
		}
	}
	return groups
}

func haversineAssign(lat1, lng1, lat2, lng2 float64) float64 {
	// approximate meters for assign grouping
	const r = 6371000.0
	dLat := (lat2 - lat1) * 0.017453292519943295
	dLng := (lng2 - lng1) * 0.017453292519943295
	a := dLat*dLat + dLng*dLng
	return r * (a * 0.5)
}
