package infrastructure

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

func TestStubRouteGenerationEngine_BuildProposals(t *testing.T) {
	var stub StubRouteGenerationEngine
	pid := uuid.New()
	out, err := stub.BuildProposals(context.Background(), domain.RouteGenerationEngineInput{
		VehicleID: uuid.New(), DriverID: uuid.New(), ArrivalDeadline: "08:00",
		FactoryLat: -23.5, FactoryLng: -46.6,
		Passengers: []domain.MotorPassenger{{ID: pid, Lat: 1, Lng: 2}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || len(out[0].PickupStops) != 1 {
		t.Fatalf("unexpected proposals: %+v", out)
	}
	if len(out[0].PickupStops[0].PassengerIDs) != 1 {
		t.Fatal("expected passenger in stop")
	}
}
