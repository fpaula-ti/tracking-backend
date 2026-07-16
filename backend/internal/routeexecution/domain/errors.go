package domain

import "fmt"

const (
	ErrCodeNoActiveJourney                 = "NO_ACTIVE_JOURNEY"
	ErrCodeJourneyRequiredBeforeRouteStart = "JOURNEY_REQUIRED_BEFORE_ROUTE_START"
	ErrCodeInvalidStateTransition          = "INVALID_STATE_TRANSITION"
	ErrCodePassengerAlreadyProcessed       = "PASSENGER_ALREADY_PROCESSED"
	ErrCodeContingencyAlreadyAssumed       = "CONTINGENCY_ALREADY_ASSUMED"
	ErrCodeJourneyAlreadyActive            = "JOURNEY_ALREADY_ACTIVE"
	ErrCodeJourneyAlreadyClosedDay         = "JOURNEY_ALREADY_CLOSED_DAY"
	ErrCodeRouteExecutionNotFound          = "ROUTE_EXECUTION_NOT_FOUND"
	ErrCodeRouteNotFound                   = "ROUTE_NOT_FOUND"
	ErrCodeRouteNotOperable                = "ROUTE_NOT_OPERABLE"
	ErrCodeDriverNotFound                  = "DRIVER_NOT_FOUND"
	ErrCodeVehicleNotActive                = "VEHICLE_NOT_ACTIVE"
	ErrCodeDriverInactive                  = "DRIVER_INACTIVE"
	ErrCodeTenantSuspended                 = "TENANT_SUSPENDED"
	ErrCodeOperationalDateMismatch         = "OPERATIONAL_DATE_MISMATCH"
	ErrCodeForbiddenExecutionOwnership     = "FORBIDDEN_EXECUTION_ACCESS"
	ErrCodeConflictUnique                  = "CONFLICT_UNIQUE"
	ErrCodeConflictClientEventReuse        = "CONFLICT_CLIENT_EVENT_REUSE"
	ErrCodeEffectiveVehicleMissing         = "VEHICLE_NOT_FOUND"
)

// CodedError is a domain error with a stable API code (HTTP mapped in handlers).
type CodedError struct {
	Code    string
	Message string
}

func (e *CodedError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	return e.Code
}

func errNoActiveJourney(msg string, args ...any) error {
	return &CodedError{Code: ErrCodeNoActiveJourney, Message: formatMsg(msg, args)}
}

// ErrNoActiveJourneyForDriver is returned when the driver has no active envelope.
func ErrNoActiveJourneyForDriver() error {
	return errNoActiveJourney("no active journey")
}

// ErrJourneyRequiredBeforeRouteStart enforces RN-17.5 / RN-09: route_start requires an active driver_journey
// matching this execution (INICIO_JORNADA before INICIO_ROTA).
func ErrJourneyRequiredBeforeRouteStart() error {
	return &CodedError{
		Code:    ErrCodeJourneyRequiredBeforeRouteStart,
		Message: "start journey before route_start",
	}
}

// ErrJourneyBlockedByRunningExecution blocks FIM_JORNADA while executions are marked in_progress under the journey.
func ErrJourneyBlockedByRunningExecution() error {
	return errNoActiveJourney("cannot close journey while a route execution is in progress")
}
func errInvalidTransition(msg string, args ...any) error {
	return &CodedError{Code: ErrCodeInvalidStateTransition, Message: formatMsg(msg, args)}
}

func errPassengerAlreadyProcessed(msg string, args ...any) error {
	return &CodedError{Code: ErrCodePassengerAlreadyProcessed, Message: formatMsg(msg, args)}
}

func errContingencyAlreadyAssumed(msg string, args ...any) error {
	return &CodedError{Code: ErrCodeContingencyAlreadyAssumed, Message: formatMsg(msg, args)}
}

// ContingencyAlreadyAssumedError expresses RN-09.8 contention when creating a successor row.
func ContingencyAlreadyAssumedError() error {
	return errContingencyAlreadyAssumed("contingency continuation already assumed")
}

func errJourneyAlreadyActive(msg string, args ...any) error {
	return &CodedError{Code: ErrCodeJourneyAlreadyActive, Message: formatMsg(msg, args)}
}

func errJourneyClosedForDay(msg string, args ...any) error {
	return &CodedError{Code: ErrCodeJourneyAlreadyClosedDay, Message: formatMsg(msg, args)}
}

// JourneyAlreadyActiveError mirrors an active-row conflict (HTTP 409).
func JourneyAlreadyActiveError() error {
	return errJourneyAlreadyActive("driver already has an active journey")
}

// JourneyAlreadyClosedDayError rejects another start on the same operational_date row after close.
func JourneyAlreadyClosedDayError() error {
	return errJourneyClosedForDay("journey already closed for operational date")
}

// OperationalMismatchError normalizes RN-09 operational_date guard rejections (HTTP 422).
func OperationalMismatchError(message string, args ...any) error {
	return errOperationalDateMismatch(message, args...)
}

func ClientEventReuseConflictError() error {
	return &CodedError{Code: ErrCodeConflictClientEventReuse, Message: "client_event_id already used"}
}

// ClientEventMalformedError means a stored idempotent record is missing expected foreign keys.
func ClientEventMalformedError() error {
	return &CodedError{Code: ErrCodeConflictClientEventReuse, Message: "malformed idempotent client_event_id record"}
}

func errExecNotFound() error {
	return &CodedError{Code: ErrCodeRouteExecutionNotFound, Message: "route execution not found"}
}

func errRouteNotFound() error {
	return &CodedError{Code: ErrCodeRouteNotFound, Message: "route not found"}
}

func errRouteNotOperable(reason string) error {
	if reason == "" {
		reason = "not_operable"
	}
	return &CodedError{Code: ErrCodeRouteNotOperable, Message: "route not operable: " + reason}
}

func errDriverNotFound() error {
	return &CodedError{Code: ErrCodeDriverNotFound, Message: "driver profile not found for authenticated user"}
}

// DriverJWTNotLinkedError preserves the handler mapping for missing driver rows.
func DriverJWTNotLinkedError() error {
	return errDriverNotFound()
}

func errVehicleNotActive() error {
	return &CodedError{Code: ErrCodeVehicleNotActive, Message: "vehicle must be active"}
}

// VehicleNotActiveBlockedError is the exported variant for callers outside the package.
func VehicleNotActiveBlockedError() error {
	return errVehicleNotActive()
}

// VehicleMissingError represents an unknown effective_vehicle_id reference.
func VehicleMissingError() error {
	return &CodedError{Code: ErrCodeEffectiveVehicleMissing, Message: "vehicle not found"}
}

func errDriverInactive() error {
	return &CodedError{Code: ErrCodeDriverInactive, Message: "driver must be active"}
}

// DriverInactiveBlockedError is exported for application wiring.
func DriverInactiveBlockedError() error {
	return errDriverInactive()
}

func errTenantSuspended() error {
	return &CodedError{Code: ErrCodeTenantSuspended, Message: "tenant is suspended"}
}

// TenantSuspendedError is returned when mutations are forbidden for suspended tenants (RN-09).
func TenantSuspendedError() error {
	return errTenantSuspended()
}

func errOperationalDateMismatch(msg string, args ...any) error {
	return &CodedError{Code: ErrCodeOperationalDateMismatch, Message: formatMsg(msg, args)}
}

func errForbiddenExecution() error {
	return &CodedError{Code: ErrCodeForbiddenExecutionOwnership, Message: "execution does not belong to driver"}
}

// ForbiddenExecutionOwnershipError exposes driver ownership mismatches for handlers.
func ForbiddenExecutionOwnershipError() error {
	return errForbiddenExecution()
}

// RouteExecutionNotFoundError returns NOT_FOUND style for executions.
func RouteExecutionNotFoundError() error {
	return errExecNotFound()
}

// RouteNotFoundError keeps route availability errors inside module 09's error vocabulary.
func RouteNotFoundError() error {
	return errRouteNotFound()
}

// RouteNotOperableError keeps module 08 operability details behind an anticorruption boundary.
func RouteNotOperableError(reason string) error {
	return errRouteNotOperable(reason)
}

// InvalidExecutionTransitionError wraps logical state-machine rejections.
func InvalidExecutionTransitionError(msg string, args ...any) error {
	return errInvalidTransition(msg, args...)
}

// PassengerDuplicateOnExecutionError wraps DB unique boarding constraint (RN-09.2).
func PassengerDuplicateOnExecutionError() error {
	return errPassengerAlreadyProcessed("passenger already boarded or marked absent on this execution")
}

func formatMsg(msg string, args []any) string {
	if msg == "" {
		return ""
	}
	if len(args) == 0 {
		return msg
	}
	return fmt.Sprintf(msg, args...)
}
