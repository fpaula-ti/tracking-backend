package domain

import (
	"errors"
	"testing"
)

func TestCodedError_Error(t *testing.T) {
	t.Parallel()
	var e *CodedError
	if e.Error() != "" {
		t.Fatalf("nil receiver: %q", e.Error())
	}
	ce := &CodedError{Code: "X", Message: "m"}
	if ce.Error() != "m" {
		t.Fatalf("want message, got %q", ce.Error())
	}
	ce2 := &CodedError{Code: "ONLY"}
	if ce2.Error() != "ONLY" {
		t.Fatalf("fallback code: got %q", ce2.Error())
	}
}

func TestDomainErrorConstructorsWrap(t *testing.T) {
	t.Parallel()
	tests := []error{
		ErrNoActiveJourneyForDriver(),
		ErrJourneyRequiredBeforeRouteStart(),
		ErrJourneyBlockedByRunningExecution(),
		ContingencyAlreadyAssumedError(),
		JourneyAlreadyActiveError(),
		JourneyAlreadyClosedDayError(),
		OperationalMismatchError("x"),
		ClientEventReuseConflictError(),
		ClientEventMalformedError(),
		RouteExecutionNotFoundError(),
		DriverJWTNotLinkedError(),
		VehicleNotActiveBlockedError(),
		VehicleMissingError(),
		DriverInactiveBlockedError(),
		TenantSuspendedError(),
		ForbiddenExecutionOwnershipError(),
		InvalidExecutionTransitionError("bad"),
		PassengerDuplicateOnExecutionError(),
	}
	for _, err := range tests {
		var coded *CodedError
		if !errors.As(err, &coded) || coded.Code == "" {
			t.Fatalf("expected *CodedError with code: %#v", err)
		}
	}
}
