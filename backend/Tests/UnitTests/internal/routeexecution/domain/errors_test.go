package domain_test

import (
	"errors"
	"testing"

	routeexecutiondomain "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

func TestCodedError_Error(t *testing.T) {
	t.Parallel()
	var e *routeexecutiondomain.CodedError
	if e.Error() != "" {
		t.Fatalf("nil receiver: %q", e.Error())
	}
	ce := &routeexecutiondomain.CodedError{Code: "X", Message: "m"}
	if ce.Error() != "m" {
		t.Fatalf("want message, got %q", ce.Error())
	}
	ce2 := &routeexecutiondomain.CodedError{Code: "ONLY"}
	if ce2.Error() != "ONLY" {
		t.Fatalf("fallback code: got %q", ce2.Error())
	}
}

func TestDomainErrorConstructorsWrap(t *testing.T) {
	t.Parallel()
	tests := []error{
		routeexecutiondomain.ErrNoActiveJourneyForDriver(),
		routeexecutiondomain.ErrJourneyRequiredBeforeRouteStart(),
		routeexecutiondomain.ErrJourneyBlockedByRunningExecution(),
		routeexecutiondomain.ContingencyAlreadyAssumedError(),
		routeexecutiondomain.JourneyAlreadyActiveError(),
		routeexecutiondomain.JourneyAlreadyClosedDayError(),
		routeexecutiondomain.OperationalMismatchError("x"),
		routeexecutiondomain.ClientEventReuseConflictError(),
		routeexecutiondomain.ClientEventMalformedError(),
		routeexecutiondomain.RouteExecutionNotFoundError(),
		routeexecutiondomain.DriverJWTNotLinkedError(),
		routeexecutiondomain.VehicleNotActiveBlockedError(),
		routeexecutiondomain.VehicleMissingError(),
		routeexecutiondomain.DriverInactiveBlockedError(),
		routeexecutiondomain.TenantSuspendedError(),
		routeexecutiondomain.ForbiddenExecutionOwnershipError(),
		routeexecutiondomain.InvalidExecutionTransitionError("bad"),
		routeexecutiondomain.PassengerDuplicateOnExecutionError(),
	}
	for _, err := range tests {
		var coded *routeexecutiondomain.CodedError
		if !errors.As(err, &coded) || coded.Code == "" {
			t.Fatalf("expected *CodedError with code: %#v", err)
		}
	}
}
