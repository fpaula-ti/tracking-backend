package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
	"github.com/jackc/pgx/v5"
)

func writeRouteExecutionErr(w http.ResponseWriter, err error) {
	var coded *rexecd.CodedError
	if errors.As(err, &coded) && coded != nil {
		switch coded.Code {
		case rexecd.ErrCodeNoActiveJourney,
			rexecd.ErrCodeJourneyRequiredBeforeRouteStart,
			rexecd.ErrCodeInvalidStateTransition,
			rexecd.ErrCodePassengerAlreadyProcessed,
			rexecd.ErrCodeVehicleNotActive,
			rexecd.ErrCodeDriverInactive,
			rexecd.ErrCodeOperationalDateMismatch:
			apierror.UnprocessableEntityWithCode(w, coded.Code, coded.Message, nil)
		case rexecd.ErrCodeJourneyAlreadyActive,
			rexecd.ErrCodeJourneyAlreadyClosedDay,
			rexecd.ErrCodeContingencyAlreadyAssumed,
			rexecd.ErrCodeConflictClientEventReuse,
			rexecd.ErrCodeConflictUnique:
			apierror.ConflictWithCode(w, coded.Code, coded.Message)
		case rexecd.ErrCodeRouteExecutionNotFound:
			apierror.NotFoundWithCode(w, coded.Code, coded.Message)
		case rexecd.ErrCodeRouteNotFound:
			apierror.NotFoundWithCode(w, coded.Code, coded.Message)
		case rexecd.ErrCodeRouteNotOperable:
			apierror.UnprocessableEntityWithCode(w, coded.Code, coded.Message, nil)
		case rexecd.ErrCodeDriverNotFound:
			apierror.NotFoundWithCode(w, coded.Code, coded.Message)
		case rexecd.ErrCodeForbiddenExecutionOwnership:
			apierror.ForbiddenWithCode(w, coded.Code, coded.Message, nil)
		case rexecd.ErrCodeTenantSuspended:
			apierror.ForbiddenWithCode(w, coded.Code, coded.Message, nil)
		case rexecd.ErrCodeEffectiveVehicleMissing:
			apierror.NotFoundWithCode(w, "VEHICLE_NOT_FOUND", coded.Message)
		default:
			apierror.UnprocessableEntityWithCode(w, coded.Code, coded.Message, nil)
		}
		return
	}

	if errors.Is(err, pgx.ErrNoRows) {
		apierror.NotFound(w, "resource not found")
		return
	}

	apierror.Handle(w, err)
}

func parsePaginationInt(s string, min, max, fallback int) int {
	v, err := strconv.Atoi(s)
	if err != nil || v < min {
		return fallback
	}
	if max > 0 && v > max {
		return max
	}
	return v
}
