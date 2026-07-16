package planning

import (
	"testing"

	"github.com/google/uuid"
)

func TestClusterByCapacity_ClosedContractMaxRoutes(t *testing.T) {
	pts := make([]PassengerPoint, 25)
	for i := range pts {
		pts[i] = PassengerPoint{ID: uuid.New(), Lat: -23.55 + float64(i)*0.01, Lng: -46.63}
	}
	clusters := ClusterByCapacity(pts, 10, 3)
	if len(clusters) != 3 {
		t.Fatalf("got %d clusters", len(clusters))
	}
}

func TestOrderPickupGroups_SingleGroup(t *testing.T) {
	g := []PickupGroup{{Lat: 1, Lng: 2, PassengerIDs: []uuid.UUID{uuid.New()}}}
	out := OrderPickupGroupsNearestNeighbor(g, 0, 0, nil)
	if len(out) != 1 {
		t.Fatal("expected 1")
	}
}

func TestValidateCreateMode_ClosedZeroContractCount(t *testing.T) {
	if err := ValidateCreateMode(ContractConstraints{ClosedContract: true, ContractedRouteCount: 0}); err != nil {
		t.Fatal(err)
	}
}

func TestVehicleCategoryAllowed_EmptyCategoryWithAllowList(t *testing.T) {
	if VehicleCategoryAllowed([]string{"van"}, "") {
		t.Fatal("empty category should fail when allow-list set")
	}
}

func TestRoutesToCreate_ZeroPassengers(t *testing.T) {
	if n := RoutesToCreate(ContractConstraints{}, 0, 50); n != 0 {
		t.Fatalf("got %d", n)
	}
}

func TestBuildDistanceMatrixFromHaversine_SinglePoint(t *testing.T) {
	m := BuildDistanceMatrixFromHaversine([]struct{ Lat, Lng float64 }{{1, 2}})
	if len(m) != 1 || m[0][0] != 0 {
		t.Fatalf("matrix: %+v", m)
	}
}

func TestRedistributePassengers_EmptyPassengers(t *testing.T) {
	out, err := RedistributePassengers(nil, []ExistingRouteSlot{{RouteID: uuid.New(), Capacity: 5}}, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Fatalf("got %+v", out)
	}
}
