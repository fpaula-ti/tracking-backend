package domain_test

import (
	"testing"

	routeexecutiondomain "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

func TestJourneyStatus_Valid(t *testing.T) {
	t.Parallel()
	for _, s := range []routeexecutiondomain.JourneyStatus{routeexecutiondomain.JourneyActive, routeexecutiondomain.JourneyClosed} {
		if !s.Valid() {
			t.Fatalf("%q should be valid", s)
		}
	}
	if bad := routeexecutiondomain.JourneyStatus("x"); bad.Valid() {
		t.Fatal("expected invalid")
	}
}

func TestRouteExecutionDirection_Valid(t *testing.T) {
	t.Parallel()
	for _, d := range []routeexecutiondomain.RouteExecutionDirection{routeexecutiondomain.DirectionOutbound, routeexecutiondomain.DirectionInbound} {
		if !d.Valid() {
			t.Fatalf("%q should be valid", d)
		}
	}
	if bad := routeexecutiondomain.RouteExecutionDirection("diagonal"); bad.Valid() {
		t.Fatal("expected invalid")
	}
}

func TestRouteExecutionStatus_Valid(t *testing.T) {
	t.Parallel()
	valid := []routeexecutiondomain.RouteExecutionStatus{
		routeexecutiondomain.ExecPlanned, routeexecutiondomain.ExecInProgress, routeexecutiondomain.ExecCompleted, routeexecutiondomain.ExecInterruptedContingency, routeexecutiondomain.ExecAwaitingDriver, routeexecutiondomain.ExecCancelled,
	}
	for _, s := range valid {
		if !s.Valid() {
			t.Fatalf("%q should be valid", s)
		}
	}
	if bad := routeexecutiondomain.RouteExecutionStatus("unknown"); bad.Valid() {
		t.Fatal("expected invalid")
	}
}

func TestExecutionEventType_ValidAndNormalize(t *testing.T) {
	t.Parallel()
	for _, e := range []routeexecutiondomain.ExecutionEventType{
		routeexecutiondomain.EventJourneyStart, routeexecutiondomain.EventJourneyEnd, routeexecutiondomain.EventRouteStart, routeexecutiondomain.EventRouteEnd,
		routeexecutiondomain.EventPassengerBoarded, routeexecutiondomain.EventPassengerAbsent, routeexecutiondomain.EventStopCompleted, routeexecutiondomain.EventNote, routeexecutiondomain.EventVehicleBreakdown,
	} {
		if !e.Valid() {
			t.Fatalf("%q should be valid", e)
		}
	}
	ev := routeexecutiondomain.ExecutionEventType("  route_start ")
	if got := ev.Normalize(); got != routeexecutiondomain.EventRouteStart {
		t.Fatalf("Normalize: got %q", got)
	}
}
