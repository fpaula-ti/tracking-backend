package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

func TestWriteRouteExecutionErr_CodedMapped(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		err      error
		wantCode int
		apiCode  string
	}{
		{"no active journey", rexecd.ErrNoActiveJourneyForDriver(), http.StatusUnprocessableEntity, rexecd.ErrCodeNoActiveJourney},
		{"journey before route_start", rexecd.ErrJourneyRequiredBeforeRouteStart(), http.StatusUnprocessableEntity, rexecd.ErrCodeJourneyRequiredBeforeRouteStart},
		{"driver not linked", rexecd.DriverJWTNotLinkedError(), http.StatusNotFound, rexecd.ErrCodeDriverNotFound},
		{"journey conflict", rexecd.JourneyAlreadyActiveError(), http.StatusConflict, rexecd.ErrCodeJourneyAlreadyActive},
		{"contingency assumed", rexecd.ContingencyAlreadyAssumedError(), http.StatusConflict, rexecd.ErrCodeContingencyAlreadyAssumed},
		{"forbidden execution", rexecd.ForbiddenExecutionOwnershipError(), http.StatusForbidden, rexecd.ErrCodeForbiddenExecutionOwnership},
		{"tenant suspended", rexecd.TenantSuspendedError(), http.StatusForbidden, rexecd.ErrCodeTenantSuspended},
		{"route not found", rexecd.RouteNotFoundError(), http.StatusNotFound, rexecd.ErrCodeRouteNotFound},
		{"route not operable", rexecd.RouteNotOperableError("not_published"), http.StatusUnprocessableEntity, rexecd.ErrCodeRouteNotOperable},
		{"pgx no rows", pgx.ErrNoRows, http.StatusNotFound, "NOT_FOUND"},
		{"coded default branch", &rexecd.CodedError{Code: "CUSTOM_UNKNOWN", Message: "boom"}, http.StatusUnprocessableEntity, "CUSTOM_UNKNOWN"},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rr := httptest.NewRecorder()
			writeRouteExecutionErr(rr, tc.err)
			if rr.Code != tc.wantCode {
				t.Fatalf("status=%d want %d", rr.Code, tc.wantCode)
			}
			var env struct {
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
				t.Fatal(err)
			}
			if env.Error.Code != tc.apiCode {
				t.Fatalf("error.code=%q want %q", env.Error.Code, tc.apiCode)
			}
		})
	}
}
