// Package apierror provides HTTP response helpers and common error types
// shared across all bounded contexts.
//
// Domain packages return typed errors (NotFoundError, ConflictError, etc.)
// which Handle() maps to the correct HTTP status without importing domain packages.
package apierror

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"
)

// ────────────────────────────────────────────────────────────
// Response types
// ────────────────────────────────────────────────────────────

// FieldError describes a single field-level validation failure.
type FieldError struct {
	Field   string `json:"field"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	// Details may be a []FieldError for validation, or a structured object (e.g. allowed values).
	Details any `json:"details,omitempty"`
}

type errorEnvelope struct {
	Error errorBody `json:"error"`
}

// ────────────────────────────────────────────────────────────
// Response helpers
// ────────────────────────────────────────────────────────────

// JSON writes v as a JSON response with the given HTTP status code.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("apierror: failed to encode response", "err", err)
	}
}

type dataEnvelope struct {
	Data any `json:"data"`
}

// JSONData writes {"data": payload} with Content-Type application/json (success envelope §4.4).
func JSONData(w http.ResponseWriter, status int, payload any) {
	JSON(w, status, dataEnvelope{Data: payload})
}

func write(w http.ResponseWriter, status int, code, message string, details any) {
	JSON(w, status, errorEnvelope{
		Error: errorBody{Code: code, Message: message, Details: details},
	})
}

// BadRequest writes a 400 response. Use for input validation failures.
func BadRequest(w http.ResponseWriter, message string, details []FieldError) {
	write(w, http.StatusBadRequest, "VALIDATION_FAILED", message, details)
}

// BadRequestWithCode writes a 400 response with a stable machine-readable code (e.g. ROUTE_CODE_REQUIRED).
func BadRequestWithCode(w http.ResponseWriter, code, message string, details any) {
	write(w, http.StatusBadRequest, code, message, details)
}

// Unauthorized writes a 401 response.
func Unauthorized(w http.ResponseWriter, message string) {
	write(w, http.StatusUnauthorized, "UNAUTHORIZED", message, nil)
}

// UnauthorizedWithCode writes a 401 response with a stable machine-readable code (envelope §4.4).
func UnauthorizedWithCode(w http.ResponseWriter, code, message string, details any) {
	write(w, http.StatusUnauthorized, code, message, details)
}

// Forbidden writes a 403 response.
func Forbidden(w http.ResponseWriter, message string) {
	write(w, http.StatusForbidden, "FORBIDDEN", message, nil)
}

// NotFound writes a 404 response.
func NotFound(w http.ResponseWriter, message string) {
	write(w, http.StatusNotFound, "NOT_FOUND", message, nil)
}

// Conflict writes a 409 response. Use for uniqueness constraint violations.
func Conflict(w http.ResponseWriter, message string) {
	write(w, http.StatusConflict, "CONFLICT", message, nil)
}

// UnprocessableEntity writes a 422 response. Use for business rule violations.
func UnprocessableEntity(w http.ResponseWriter, message string) {
	write(w, http.StatusUnprocessableEntity, "BUSINESS_RULE_VIOLATION", message, nil)
}

// TooManyRequests writes a 429 response.
func TooManyRequests(w http.ResponseWriter) {
	write(w, http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "too many requests", nil)
}

// InternalServerError writes a 500 response. Never expose internal details.
func InternalServerError(w http.ResponseWriter) {
	write(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error", nil)
}

// MethodNotAllowed writes a 405 response with the standard error envelope.
func MethodNotAllowed(w http.ResponseWriter, message string) {
	write(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", message, nil)
}

// ConflictWithCode writes a 409 response with a stable machine-readable code.
func ConflictWithCode(w http.ResponseWriter, code, message string) {
	write(w, http.StatusConflict, code, message, nil)
}

// NotFoundWithCode writes a 404 response with a stable machine-readable code.
func NotFoundWithCode(w http.ResponseWriter, code, message string) {
	write(w, http.StatusNotFound, code, message, nil)
}

// UnprocessableEntityWithCode writes a 422 response with a stable code and optional details.
func UnprocessableEntityWithCode(w http.ResponseWriter, code, message string, details any) {
	write(w, http.StatusUnprocessableEntity, code, message, details)
}

// ForbiddenWithCode writes a 403 response with a stable machine-readable code and optional details.
func ForbiddenWithCode(w http.ResponseWriter, code, message string, details any) {
	write(w, http.StatusForbidden, code, message, details)
}

// ServiceUnavailableWithCode writes a 503 response with a stable machine-readable code.
func ServiceUnavailableWithCode(w http.ResponseWriter, code, message string) {
	write(w, http.StatusServiceUnavailable, code, message, nil)
}

// ────────────────────────────────────────────────────────────
// Common domain error types
// ────────────────────────────────────────────────────────────
// Domain packages return these types (or wrap them with fmt.Errorf("%w", ...)).
// Handle() uses errors.As to map them to HTTP responses without
// importing domain packages.

// NotFoundError is returned when a tenant-scoped resource does not exist.
type NotFoundError struct {
	Resource string // e.g. "driver", "route"
}

func (e *NotFoundError) Error() string { return e.Resource + " not found" }

// ConflictError is returned on uniqueness constraint violations.
type ConflictError struct {
	Message string
}

func (e *ConflictError) Error() string { return e.Message }

// BusinessRuleError is returned when a domain rule is violated (→ 422).
type BusinessRuleError struct {
	Code    string // stable machine-readable code for i18n
	Message string
}

func (e *BusinessRuleError) Error() string { return e.Message }

// ValidationError is returned for field-level input validation failures.
type ValidationError struct {
	Field   string
	Rule    string
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

// ────────────────────────────────────────────────────────────
// Central error → HTTP mapper
// ────────────────────────────────────────────────────────────

// Handle maps common domain error types to HTTP responses.
// Handlers call this as the last resort after their own specific checks.
func Handle(w http.ResponseWriter, err error) {
	var nfe *NotFoundError
	if errors.As(err, &nfe) {
		NotFound(w, nfe.Error())
		return
	}

	var ce *ConflictError
	if errors.As(err, &ce) {
		Conflict(w, ce.Error())
		return
	}

	var bre *BusinessRuleError
	if errors.As(err, &bre) {
		UnprocessableEntity(w, bre.Error())
		return
	}

	var ve *ValidationError
	if errors.As(err, &ve) {
		BadRequest(w, ve.Error(), []FieldError{
			{Field: ve.Field, Rule: ve.Rule, Message: ve.Message},
		})
		return
	}

	if tryMapPostgresSchemaError(w, err) {
		return
	}

	slog.Error("unhandled error", "err", err)
	InternalServerError(w)
}

// tryMapPostgresSchemaError maps missing column/table (migrations not applied or wrong version) to 503.
// Avoids opaque 500 when the DB schema lags behind the application.
func tryMapPostgresSchemaError(w http.ResponseWriter, err error) bool {
	var pe *pgconn.PgError
	if !errors.As(err, &pe) {
		return false
	}
	switch pe.Code {
	case "42703", "42P01": // undefined_column, undefined_table
		slog.Warn("postgres schema mismatch", "code", pe.Code, "message", pe.Message)
		ServiceUnavailableWithCode(w, "SCHEMA_NOT_READY", "database schema is not up to date; run migrations")
		return true
	default:
		return false
	}
}
