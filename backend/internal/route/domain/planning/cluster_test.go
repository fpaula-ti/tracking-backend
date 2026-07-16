package planning

import (
	"testing"

	"github.com/google/uuid"
)

func TestClusterByCapacity_130Passengers_Capacity50_ThreeRoutes(t *testing.T) {
	pts := make([]PassengerPoint, 130)
	for i := range pts {
		pts[i] = PassengerPoint{ID: uuid.New(), Lat: float64(i) * 0.001, Lng: -46.0}
	}
	clusters := ClusterByCapacity(pts, 50, 0)
	if len(clusters) != 3 {
		t.Fatalf("got %d clusters, want 3", len(clusters))
	}
	total := 0
	for _, c := range clusters {
		if len(c) > 50 {
			t.Fatalf("cluster size %d > 50", len(c))
		}
		total += len(c)
	}
	if total != 130 {
		t.Fatalf("total %d != 130", total)
	}
}

func TestRoutesToCreate_ClosedContract_FirstMount_TenRoutes(t *testing.T) {
	n := RoutesToCreate(ContractConstraints{
		ClosedContract:       true,
		ContractedRouteCount: 10,
		ExistingRouteCount:   0,
	}, 300, 44)
	if n != 10 {
		t.Fatalf("got %d routes, want 10", n)
	}
}

func TestValidateCreateMode_ContractFull(t *testing.T) {
	err := ValidateCreateMode(ContractConstraints{
		ClosedContract:       true,
		ContractedRouteCount: 10,
		ExistingRouteCount:   10,
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestRedistributePassengers_CapacityExceeded(t *testing.T) {
	rid := uuid.New()
	_, err := RedistributePassengers(
		[]PassengerPoint{{ID: uuid.New()}, {ID: uuid.New()}},
		[]ExistingRouteSlot{{RouteID: rid, Capacity: 1, Occupied: 1}},
		50,
	)
	if err == nil {
		t.Fatal("expected capacity error")
	}
}
