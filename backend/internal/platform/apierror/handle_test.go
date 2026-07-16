package apierror

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestHandle_PostgresUndefinedColumnMapsTo503(t *testing.T) {
	rec := httptest.NewRecorder()
	err := &pgconn.PgError{Code: "42703", Message: `column "slug" does not exist`}
	Handle(rec, err)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
}

func TestHandle_PostgresUndefinedTableMapsTo503(t *testing.T) {
	rec := httptest.NewRecorder()
	err := &pgconn.PgError{Code: "42P01", Message: `relation "x" does not exist`}
	Handle(rec, err)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
}

func TestHandle_OtherPgErrorStill500(t *testing.T) {
	rec := httptest.NewRecorder()
	err := &pgconn.PgError{Code: "23505", Message: "unique_violation"}
	Handle(rec, err)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}

func TestHandle_NonPgError500(t *testing.T) {
	rec := httptest.NewRecorder()
	Handle(rec, errors.New("plain"))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}
