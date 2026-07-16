package infrastructure

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestIsUniqueClientEventViolation(t *testing.T) {
	t.Parallel()
	if !isUniqueClientEventViolation(&pgconn.PgError{
		Code:           pgUniqueViolation,
		ConstraintName: "uq_operational_cost_events_tenant_client_event",
	}) {
		t.Fatal("expected true for matching constraint")
	}
	if isUniqueClientEventViolation(&pgconn.PgError{
		Code:           pgUniqueViolation,
		ConstraintName: "other_constraint",
	}) {
		t.Fatal("expected false for other constraint")
	}
	if isUniqueClientEventViolation(errors.New("plain")) {
		t.Fatal("expected false for non-pg error")
	}
}
