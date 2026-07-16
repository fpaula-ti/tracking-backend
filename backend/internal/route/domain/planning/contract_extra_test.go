package planning

import (
	"testing"

	"github.com/google/uuid"
)

func TestRoutesToCreate_OpenContract(t *testing.T) {
	n := RoutesToCreate(ContractConstraints{ClosedContract: false}, 130, 50)
	if n != 3 {
		t.Fatalf("got %d, want 3", n)
	}
}

func TestVehicleCategoryAllowed(t *testing.T) {
	if !VehicleCategoryAllowed(nil, "bus") {
		t.Fatal("empty allow list should allow any")
	}
	if VehicleCategoryAllowed([]string{"van"}, "bus") {
		t.Fatal("bus not in allow list")
	}
	if !VehicleCategoryAllowed([]string{"van", "bus"}, "bus") {
		t.Fatal("bus should be allowed")
	}
}

func TestValidateCreateMode_OpenContract(t *testing.T) {
	if err := ValidateCreateMode(ContractConstraints{ClosedContract: false}); err != nil {
		t.Fatal(err)
	}
}

func TestRedistributePassengers_HappyPath(t *testing.T) {
	rid := uuid.New()
	p1 := PassengerPoint{ID: uuid.New()}
	p2 := PassengerPoint{ID: uuid.New()}
	out, err := RedistributePassengers(
		[]PassengerPoint{p1, p2},
		[]ExistingRouteSlot{{RouteID: rid, Capacity: 5, Occupied: 0}},
		50,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || len(out[0].PassengerIDs) != 2 {
		t.Fatalf("unexpected assignments: %+v", out)
	}
}
