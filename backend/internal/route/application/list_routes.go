package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// ListRoutesUseCase lists tenant routes with optional filters.
type ListRoutesUseCase struct {
	repo      domain.RouteRepository
	passenger domain.PassengerReader
}

func NewListRoutesUseCase(repo domain.RouteRepository, passenger domain.PassengerReader) *ListRoutesUseCase {
	return &ListRoutesUseCase{repo: repo, passenger: passenger}
}

type ListRoutesInput struct {
	TenantID          uuid.UUID
	CarrierID         *uuid.UUID
	Status            *domain.RouteStatus
	OperationalStatus *domain.OperationalStatus
	ApprovalStatus    *domain.ApprovalStatus
	VehicleID         *uuid.UUID
	DriverID          *uuid.UUID
	Search            string
	Page              int
	Limit             int
}

type ListRoutesOutput struct {
	Routes           []domain.Route
	Total            int
	PassengerCounts  map[uuid.UUID]int // active passengers per route_id
}

func (uc *ListRoutesUseCase) Execute(ctx context.Context, in ListRoutesInput) (ListRoutesOutput, error) {
	filter := domain.RouteFilter{
		TenantID:          in.TenantID,
		CarrierID:         in.CarrierID,
		Status:            in.Status,
		OperationalStatus: in.OperationalStatus,
		ApprovalStatus:    in.ApprovalStatus,
		VehicleID:         in.VehicleID,
		DriverID:          in.DriverID,
		Search:            in.Search,
		Page:              in.Page,
		Limit:             in.Limit,
	}
	routes, total, err := uc.repo.List(ctx, filter)
	if err != nil {
		return ListRoutesOutput{}, err
	}

	counts := map[uuid.UUID]int{}
	if len(routes) > 0 {
		routeIDs := make([]uuid.UUID, len(routes))
		for i := range routes {
			routeIDs[i] = routes[i].ID
		}
		var err error
		counts, err = uc.passenger.CountActivePassengersForRoutes(ctx, in.TenantID, routeIDs)
		if err != nil {
			return ListRoutesOutput{}, err
		}
		if counts == nil {
			counts = map[uuid.UUID]int{}
		}
	}

	return ListRoutesOutput{Routes: routes, Total: total, PassengerCounts: counts}, nil
}
