package infrastructure

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// StubRouteGenerationEngine returns a single route proposal aggregating all bag passengers (MVP I1).
type StubRouteGenerationEngine struct{}

// BuildProposals implements domain.RouteGenerationEngine.
func (StubRouteGenerationEngine) BuildProposals(_ context.Context, in domain.RouteGenerationEngineInput) ([]domain.ProposedRoute, error) {
	ids := make([]uuid.UUID, len(in.Passengers))
	for i, p := range in.Passengers {
		ids[i] = p.ID
	}
	return []domain.ProposedRoute{{
		Name:            "Auto proposal",
		VehicleID:       in.VehicleID,
		DriverID:        in.DriverID,
		ArrivalDeadline: in.ArrivalDeadline,
		PickupStops: []domain.ProposedPickupStop{{
			Seq: 1, Lat: in.FactoryLat, Lng: in.FactoryLng, PassengerIDs: ids,
		}},
		FactoryLat: in.FactoryLat,
		FactoryLng: in.FactoryLng,
	}}, nil
}

var _ domain.RouteGenerationEngine = StubRouteGenerationEngine{}
