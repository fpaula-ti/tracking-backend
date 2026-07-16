package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestRouteStatus_Valid(t *testing.T) {
	if !RouteStatusDraft.Valid() || !RouteStatusPublished.Valid() || !RouteStatusArchived.Valid() {
		t.Fatal("expected valid route statuses")
	}
	if RouteStatus("x").Valid() {
		t.Fatal("invalid status should fail")
	}
}

func TestApprovalStatus_Valid(t *testing.T) {
	if !ApprovalApproved.Valid() || !ApprovalAwaitingApproval.Valid() {
		t.Fatal("expected valid approval statuses")
	}
	if ApprovalStatus("x").Valid() {
		t.Fatal("invalid approval status should fail")
	}
}

func TestOperationalStatus_ValidAll(t *testing.T) {
	for _, s := range []OperationalStatus{OperationalInactive, OperationalActive, OperationalInactivePending} {
		if !s.Valid() {
			t.Fatalf("%s should be valid", s)
		}
	}
	if OperationalStatus("bad").Valid() {
		t.Fatal("invalid operational status should fail")
	}
}

func TestGenerateMode_Valid(t *testing.T) {
	if !GenerateModeCreate.Valid() || !GenerateModeRedistribute.Valid() {
		t.Fatal("expected valid generate modes")
	}
	if GenerateMode("x").Valid() {
		t.Fatal("invalid mode should fail")
	}
}

func TestRouteGenerationExecutionStatus_Valid(t *testing.T) {
	if !RouteGenerationExecutionPending.Valid() || !RouteGenerationExecutionClosed.Valid() {
		t.Fatal("expected valid execution statuses")
	}
	if RouteGenerationExecutionStatus("x").Valid() {
		t.Fatal("invalid execution status should fail")
	}
}

func TestRouteGenerationLinkStatus_Valid(t *testing.T) {
	for _, s := range []RouteGenerationLinkStatus{
		RouteGenerationLinkPending, RouteGenerationLinkApproved, RouteGenerationLinkRejected,
	} {
		if !s.Valid() {
			t.Fatalf("%s should be valid", s)
		}
	}
	if RouteGenerationLinkStatus("x").Valid() {
		t.Fatal("invalid link status should fail")
	}
}

func TestRoute_RequireOperableForExecutionStart_allReasons(t *testing.T) {
	cases := []struct {
		name   string
		r      Route
		reason string
	}{
		{"not published", Route{ApprovalStatus: ApprovalApproved, Status: RouteStatusDraft, OperationalStatus: OperationalActive}, "not_published"},
		{"not active", Route{ApprovalStatus: ApprovalApproved, Status: RouteStatusPublished, OperationalStatus: OperationalInactive}, "not_operationally_active"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.r.RequireOperableForExecutionStart()
			var rno *RouteNotOperableError
			if !errors.As(err, &rno) || rno.Reason != tc.reason {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestDomainErrors_ErrorMessages(t *testing.T) {
	cause := errors.New("timeout")
	checks := []struct {
		err error
		sub string
	}{
		{&ValidationError{Message: "bad field"}, "bad field"},
		{&RouteNotFoundError{}, "route not found"},
		{&VehicleUnavailableError{}, "vehicle unavailable"},
		{&DriverInactiveError{}, "driver inactive"},
		{&ClientInactiveError{}, "client inactive"},
		{&CrossTenantReferenceError{Field: "vehicle_id"}, "vehicle_id"},
		{&CapacityExceededError{Capacity: 10, Passengers: 12}, "12"},
		{&DurationExceedsLimitError{Max: 60, Estimated: 90}, "90"},
		{&NoGeometryError{}, "geometry not calculated"},
		{&DurationOverrideNotNeededError{}, "duration override not needed"},
		{&RouteImmutableError{Reason: "archived"}, "archived"},
		{&DuplicateRouteCodeError{}, "duplicate route code"},
		{&RouteCodeRequiredError{}, "route code is required"},
		{&InternalCodeImmutableError{}, "internal_code is immutable"},
		{&ClientIDImmutableError{}, "client_id cannot be changed"},
		{&OperationalStatusReadonlyError{}, "operational_status cannot be changed"},
		{&InvalidOperationalTransitionError{From: OperationalActive, To: OperationalInactive}, "invalid operational_status"},
		{&PickupPointsUnavailableError{}, "pickup_points not available"},
		{&RoutingEngineUnavailableError{Cause: cause}, "timeout"},
		{&RoutingEngineUnavailableError{}, "routing engine unavailable"},
		{&ActiveExecutionsBlockArchiveError{}, "cannot archive route"},
		{&StatusTransitionNotAllowedError{Message: "use publish"}, "use publish"},
		{&NoActivePickupPointsError{}, "pickup point"},
		{&RouteNotOperableError{Reason: "awaiting_approval"}, "awaiting_approval"},
		{&RouteNotOperableError{}, "route not operable"},
		{&BagEmptyError{}, "no active passengers in bag"},
		{&NoTemplateRouteError{}, "manual route"},
		{&RouteGenerationExecutionNotFoundError{}, "execution not found"},
		{&RouteProposalStateError{}, "pending proposal"},
		{&NoPassengersSelectedError{}, "no passengers selected"},
		{&NoGeocodedPassengersError{}, "no geocoded passengers"},
		{&RoutingUnavailableError{Cause: cause}, "timeout"},
		{&RoutingUnavailableError{}, "routing unavailable"},
		{&CreateDisabledContractFullError{}, "contracted route count"},
		{&RedistributeNoRoutesError{}, "no existing routes"},
		{&CapacityExceededClosedContractError{Requested: 50, Available: 40}, "insufficient capacity"},
		{&VehicleTypeNotAllowedError{Category: "van"}, "vehicle category"},
	}
	for _, c := range checks {
		if c.err.Error() == "" {
			t.Fatalf("empty error for %T", c.err)
		}
		if c.sub != "" && !strings.Contains(c.err.Error(), c.sub) {
			t.Fatalf("%T: want substring %q in %q", c.err, c.sub, c.err.Error())
		}
	}
}
