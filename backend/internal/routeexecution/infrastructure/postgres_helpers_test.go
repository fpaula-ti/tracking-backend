package infrastructure

import (
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestIsUniqueViolation(t *testing.T) {
	t.Parallel()
	err := &pgconn.PgError{Code: pgUniqueViolation}
	if !isUniqueViolation(err) {
		t.Fatal("expected violation")
	}
	if isUniqueViolation(nil) {
		t.Fatal("nil must be false")
	}
}
