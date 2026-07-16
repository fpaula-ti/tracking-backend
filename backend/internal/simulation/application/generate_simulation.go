package application

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

// GenerateSimulationUseCase runs K-Means → NN → routing and persists the result (RN-14.1, RN-14.4, RN-14.5).
type GenerateSimulationUseCase struct {
	repo       domain.SimulationRepository
	routes     domain.RouteReader
	passengers domain.PassengerReader
	baseline   domain.FinancialBaselineReader
	routing    domain.RoutingEngine
}

func NewGenerateSimulationUseCase(
	repo domain.SimulationRepository,
	routes domain.RouteReader,
	passengers domain.PassengerReader,
	baseline domain.FinancialBaselineReader,
	routing domain.RoutingEngine,
) *GenerateSimulationUseCase {
	return &GenerateSimulationUseCase{
		repo: repo, routes: routes, passengers: passengers, baseline: baseline, routing: routing,
	}
}

func (uc *GenerateSimulationUseCase) Run(ctx context.Context, tenantID, simulationID uuid.UUID) error {
	sim, err := uc.repo.GetByID(ctx, tenantID, simulationID)
	if err != nil {
		return err
	}
	routes, err := uc.routes.GetRoutesForSimulation(ctx, tenantID, sim.ClientID, sim.InputRouteIDs)
	if err != nil {
		return err
	}
	passengers, err := uc.passengers.GetActivePassengersByRoute(ctx, tenantID, sim.InputRouteIDs)
	if err != nil {
		return err
	}

	var kmBefore float64
	for _, r := range routes {
		kmBefore += r.TotalKm
	}

	points := make([]domain.PickupPoint, 0, len(passengers))
	for _, p := range passengers {
		points = append(points, domain.PickupPoint{ID: p.ID, Lat: p.Lat, Lng: p.Lng})
	}

	k := parseMaxRoutes(sim.Parameters, len(routes))
	clusters := domain.KMeansCluster(points, k, 30)

	proposed := domain.ProposedRoutes{Routes: make([]domain.ProposedRoute, 0, len(clusters))}
	var kmAfter float64
	for i, cluster := range clusters {
		if len(cluster.Points) == 0 {
			continue
		}
		depot := domain.LatLng{Lat: cluster.Centroid.Lat, Lng: cluster.Centroid.Lng}
		if i < len(routes) {
			r := routes[i]
			depot = domain.LatLng{Lat: r.DepotLat, Lng: r.DepotLng}
		}
		ordered := domain.NearestNeighborOrder(depot, cluster.Points)
		coords := []domain.LatLng{depot}
		stops := make([]domain.ProposedRouteStop, 0, len(ordered))
		for seq, pt := range ordered {
			coords = append(coords, domain.LatLng{Lat: pt.Lat, Lng: pt.Lng})
			stops = append(stops, domain.ProposedRouteStop{
				SequenceOrder: seq + 1,
				PickupPointID: pt.ID,
				Lat:           pt.Lat,
				Lng:           pt.Lng,
			})
		}
		var polyline string
		var routeKm, durationMin float64
		if uc.routing != nil && len(coords) >= 2 {
			polyline, routeKm, durationMin, err = uc.routing.RouteGeometry(ctx, coords)
			if err != nil {
				slog.Warn("simulation routing fallback to haversine sum", "simulation_id", simulationID, "err", err)
				routeKm = haversinePathKm(coords)
			}
		} else {
			routeKm = haversinePathKm(coords)
		}
		kmAfter += routeKm
		suggestedVehicle := uuid.Nil
		if i < len(routes) {
			suggestedVehicle = routes[i].VehicleID
		}
		proposed.Routes = append(proposed.Routes, domain.ProposedRoute{
			SuggestedVehicleID: suggestedVehicle,
			Polyline:           polyline,
			Km:                 routeKm,
			DurationMin:        durationMin,
			Stops:              stops,
		})
	}

	costPerKm := decimal.Zero
	if len(routes) > 0 && uc.baseline != nil {
		if v, ok, err := uc.baseline.LatestCostPerKm(ctx, tenantID, routes[0].ID); err == nil && ok {
			costPerKm = v
		}
	}
	savingsDec, confidenceDec := domain.EstimateSavings(kmBefore, kmAfter, costPerKm)
	savingsF, _ := savingsDec.Float64()
	confidenceF, _ := confidenceDec.Float64()
	costBeforeF, _ := costPerKm.Mul(decimal.NewFromFloat(kmBefore)).Float64()
	costAfterF, _ := costPerKm.Mul(decimal.NewFromFloat(kmAfter)).Float64()

	result := &domain.SimulationResult{
		ID:                    uuid.New(),
		TenantID:              tenantID,
		SimulationID:          simulationID,
		KmBefore:              floatPtr(kmBefore),
		KmAfter:               floatPtr(kmAfter),
		EstimatedCostBefore:   floatPtr(costBeforeF),
		EstimatedCostAfter:    floatPtr(costAfterF),
		EstimatedSavings:      floatPtr(savingsF),
		ConfidenceIntervalPct: floatPtr(confidenceF),
		ProposedRoutes:        proposed,
		Disclaimers:           domain.DefaultDisclaimers(),
	}
	return uc.repo.SaveResult(ctx, result)
}

func haversinePathKm(coords []domain.LatLng) float64 {
	if len(coords) < 2 {
		return 0
	}
	var meters float64
	for i := 1; i < len(coords); i++ {
		meters += domain.HaversineLatLng(coords[i-1], coords[i])
	}
	return meters / 1000.0
}
