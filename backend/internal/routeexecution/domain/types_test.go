package domain

import "testing"

func TestJourneyStatus_Valid(t *testing.T) {
	t.Parallel()
	for _, s := range []JourneyStatus{JourneyActive, JourneyClosed} {
		if !s.Valid() {
			t.Fatalf("%q should be valid", s)
		}
	}
	if bad := JourneyStatus("x"); bad.Valid() {
		t.Fatal("expected invalid")
	}
}

func TestRouteExecutionDirection_Valid(t *testing.T) {
	t.Parallel()
	for _, d := range []RouteExecutionDirection{DirectionOutbound, DirectionInbound} {
		if !d.Valid() {
			t.Fatalf("%q should be valid", d)
		}
	}
	if bad := RouteExecutionDirection("diagonal"); bad.Valid() {
		t.Fatal("expected invalid")
	}
}

func TestRouteExecutionStatus_Valid(t *testing.T) {
	t.Parallel()
	valid := []RouteExecutionStatus{
		ExecPlanned, ExecInProgress, ExecCompleted, ExecInterruptedContingency, ExecAwaitingDriver, ExecCancelled,
	}
	for _, s := range valid {
		if !s.Valid() {
			t.Fatalf("%q should be valid", s)
		}
	}
	if bad := RouteExecutionStatus("unknown"); bad.Valid() {
		t.Fatal("expected invalid")
	}
}

func TestExecutionEventType_ValidAndNormalize(t *testing.T) {
	t.Parallel()
	for _, e := range []ExecutionEventType{
		EventJourneyStart, EventJourneyEnd, EventRouteStart, EventRouteEnd,
		EventPassengerBoarded, EventPassengerAbsent, EventStopCompleted, EventNote, EventVehicleBreakdown,
	} {
		if !e.Valid() {
			t.Fatalf("%q should be valid", e)
		}
	}
	ev := ExecutionEventType("  route_start ")
	if got := ev.Normalize(); got != EventRouteStart {
		t.Fatalf("Normalize: got %q", got)
	}
}
