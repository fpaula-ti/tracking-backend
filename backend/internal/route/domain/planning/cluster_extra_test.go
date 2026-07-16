package planning

import (
	"testing"

	"github.com/google/uuid"
)

func TestClusterByCapacity_Empty(t *testing.T) {
	if got := ClusterByCapacity(nil, 50, 0); got != nil {
		t.Fatalf("got %v", got)
	}
}

func TestClusterByCapacity_GreedyOpen(t *testing.T) {
	pts := []PassengerPoint{
		{ID: uuid.New()}, {ID: uuid.New()}, {ID: uuid.New()},
	}
	clusters := ClusterByCapacity(pts, 2, 0)
	if len(clusters) != 2 {
		t.Fatalf("got %d clusters", len(clusters))
	}
}

func TestRoutesToCreate_ClosedWithExisting(t *testing.T) {
	n := RoutesToCreate(ContractConstraints{
		ClosedContract:       true,
		ContractedRouteCount: 10,
		ExistingRouteCount:   2,
	}, 100, 50)
	if n != 2 {
		t.Fatalf("got %d, want 2", n)
	}
}

func TestRedistributePassengers_TwoRoutes(t *testing.T) {
	r1, r2 := uuid.New(), uuid.New()
	out, err := RedistributePassengers(
		[]PassengerPoint{{ID: uuid.New()}, {ID: uuid.New()}, {ID: uuid.New()}},
		[]ExistingRouteSlot{
			{RouteID: r1, Capacity: 2, Occupied: 0},
			{RouteID: r2, Capacity: 2, Occupied: 0},
		},
		50,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 {
		t.Fatalf("got %d assignments", len(out))
	}
}

func TestExistingRouteSlot_RemainingCapacity(t *testing.T) {
	s := ExistingRouteSlot{Capacity: 10, Occupied: 12}
	if s.RemainingCapacity() != 0 {
		t.Fatal("expected 0")
	}
}
