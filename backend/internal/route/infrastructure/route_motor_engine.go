package infrastructure

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
	"github.com/FlavioVilaca/tracking/internal/route/domain/planning"
)

const defaultMergeRadiusM = 50.0

// RouteMotorEngine implements domain.RouteGenerationEngine with OSRM sequencing (RN-08.24).
type RouteMotorEngine struct {
	osrm *OSRMTableClient
}

// NewRouteMotorEngine constructs the motor engine.
func NewRouteMotorEngine(osrm *OSRMTableClient) *RouteMotorEngine {
	return &RouteMotorEngine{osrm: osrm}
}

// BuildProposals implements domain.RouteGenerationEngine.
func (e *RouteMotorEngine) BuildProposals(ctx context.Context, in domain.RouteGenerationEngineInput) ([]domain.ProposedRoute, error) {
	points := make([]planning.PassengerPoint, len(in.Passengers))
	for i, p := range in.Passengers {
		points[i] = planning.PassengerPoint{ID: p.ID, Lat: p.Lat, Lng: p.Lng}
	}
	switch in.Mode {
	case domain.GenerateModeCreate:
		return e.buildCreate(ctx, in, points)
	case domain.GenerateModeRedistribute:
		return e.buildRedistribute(ctx, in, points)
	default:
		return nil, fmt.Errorf("invalid generate mode")
	}
}

func (e *RouteMotorEngine) buildCreate(ctx context.Context, in domain.RouteGenerationEngineInput, points []planning.PassengerPoint) ([]domain.ProposedRoute, error) {
	cc := planning.ContractConstraints{
		ClosedContract:       in.Contract.Modality == "closed_contract",
		ContractedRouteCount: in.Contract.ContractedRouteCount,
		ExistingRouteCount:   in.Contract.ExistingRouteCount,
	}
	if err := planning.ValidateCreateMode(cc); err != nil {
		return nil, err
	}
	if !planning.VehicleCategoryAllowed(in.Contract.AllowedVehicleCategories, in.Contract.VehicleCategory) {
		return nil, &domain.VehicleTypeNotAllowedError{Category: in.Contract.VehicleCategory}
	}
	cap := in.Contract.VehicleCapacity
	if cap < 1 {
		cap = len(points)
	}
	maxRoutes := planning.RoutesToCreate(cc, len(points), cap)
	if cc.ClosedContract && cc.ExistingRouteCount == 0 && cc.ContractedRouteCount > 0 {
		maxRoutes = cc.ContractedRouteCount
	}
	clusters := planning.ClusterByCapacity(points, cap, maxRoutes)
	var out []domain.ProposedRoute
	for i, cluster := range clusters {
		groups := planning.GroupByCoordinates(cluster, defaultMergeRadiusM)
		groups, err := e.orderGroups(ctx, groups, in.FactoryLat, in.FactoryLng)
		if err != nil {
			return nil, &domain.RoutingUnavailableError{Cause: err}
		}
		stops := proposedStopsFromGroups(groups)
		out = append(out, domain.ProposedRoute{
			Name:            fmt.Sprintf("Proposta %d", i+1),
			VehicleID:       in.VehicleID,
			DriverID:        in.DriverID,
			ArrivalDeadline: in.ArrivalDeadline,
			PickupStops:     stops,
			FactoryLat:      in.FactoryLat,
			FactoryLng:      in.FactoryLng,
		})
	}
	return out, nil
}

func (e *RouteMotorEngine) buildRedistribute(ctx context.Context, in domain.RouteGenerationEngineInput, points []planning.PassengerPoint) ([]domain.ProposedRoute, error) {
	slots := make([]planning.ExistingRouteSlot, len(in.ExistingRoutes))
	for i, r := range in.ExistingRoutes {
		slots[i] = planning.ExistingRouteSlot{
			RouteID:         r.RouteID,
			VehicleID:       r.VehicleID,
			Capacity:        r.Capacity,
			Occupied:        r.Occupied,
			VehicleCategory: r.VehicleCategory,
		}
	}
	assignments, err := planning.RedistributePassengers(points, slots, defaultMergeRadiusM)
	if err != nil {
		return nil, err
	}
	var out []domain.ProposedRoute
	for _, a := range assignments {
		groups, err := e.orderGroups(ctx, a.NewPickupGroups, in.FactoryLat, in.FactoryLng)
		if err != nil {
			return nil, &domain.RoutingUnavailableError{Cause: err}
		}
		rid := a.RouteID
		slot := findSlot(in.ExistingRoutes, rid)
		out = append(out, domain.ProposedRoute{
			Name:            "Redistribuição",
			VehicleID:       slot.VehicleID,
			DriverID:        in.DriverID,
			ArrivalDeadline: in.ArrivalDeadline,
			PickupStops:     proposedStopsFromGroups(groups),
			FactoryLat:      in.FactoryLat,
			FactoryLng:      in.FactoryLng,
			ExistingRouteID: &rid,
		})
	}
	return out, nil
}

func findSlot(slots []domain.MotorExistingRoute, id uuid.UUID) domain.MotorExistingRoute {
	for _, s := range slots {
		if s.RouteID == id {
			return s
		}
	}
	return domain.MotorExistingRoute{}
}

func (e *RouteMotorEngine) orderGroups(ctx context.Context, groups []planning.PickupGroup, factoryLat, factoryLng float64) ([]planning.PickupGroup, error) {
	if len(groups) <= 1 {
		return groups, nil
	}
	coords := make([]struct{ Lat, Lng float64 }, len(groups)+1)
	for i, g := range groups {
		coords[i] = struct{ Lat, Lng float64 }{g.Lat, g.Lng}
	}
	coords[len(groups)] = struct{ Lat, Lng float64 }{factoryLat, factoryLng}
	if e.osrm == nil {
		return nil, fmt.Errorf("osrm table client not configured")
	}
	dist, err := e.osrm.DurationMatrix(ctx, coords)
	if err != nil {
		return nil, err
	}
	if dist == nil {
		return nil, fmt.Errorf("osrm returned empty duration matrix")
	}
	// Matrix only among pickups (exclude factory index from NN start).
	pickupDist := make(planning.DistanceMatrix, len(groups))
	for i := range pickupDist {
		pickupDist[i] = make([]float64, len(groups))
		for j := range pickupDist[i] {
			pickupDist[i][j] = dist[i][j]
		}
	}
	return planning.OrderPickupGroupsNearestNeighbor(groups, factoryLat, factoryLng, pickupDist), nil
}

func proposedStopsFromGroups(groups []planning.PickupGroup) []domain.ProposedPickupStop {
	stops := make([]domain.ProposedPickupStop, len(groups))
	for i, g := range groups {
		stops[i] = domain.ProposedPickupStop{
			Seq:          i + 1,
			Lat:          g.Lat,
			Lng:          g.Lng,
			PassengerIDs: append([]uuid.UUID(nil), g.PassengerIDs...),
		}
	}
	return stops
}

var _ domain.RouteGenerationEngine = (*RouteMotorEngine)(nil)
