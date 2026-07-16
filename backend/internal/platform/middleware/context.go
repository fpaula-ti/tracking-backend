// Package middleware provides cross-cutting HTTP middleware and context helpers.
//
// JWT validation, tenant resolution, and RBAC are implemented here when
// module 02 (identity) is complete. This file defines the context key types
// and accessor functions used by all bounded contexts.
package middleware

import (
	"context"

	"github.com/google/uuid"
)

// contextKey is an unexported type for context keys to avoid collisions.
type contextKey int

const (
	ctxKeyTenantID contextKey = iota
	ctxKeyUserID
	ctxKeyUserRole
	ctxKeyCorrelationID
)

// ────────────────────────────────────────────────────────────
// Setters — used by middleware implementations (module 02)
// ────────────────────────────────────────────────────────────

// WithTenantID stores the tenant UUID in the context.
// Called by TenantResolver middleware after JWT validation.
func WithTenantID(ctx context.Context, tenantID uuid.UUID) context.Context {
	return context.WithValue(ctx, ctxKeyTenantID, tenantID)
}

// WithUserID stores the user UUID in the context.
func WithUserID(ctx context.Context, userID uuid.UUID) context.Context {
	return context.WithValue(ctx, ctxKeyUserID, userID)
}

// WithUserRole stores the user's role in the context.
func WithUserRole(ctx context.Context, role string) context.Context {
	return context.WithValue(ctx, ctxKeyUserRole, role)
}

// WithCorrelationID stores the request correlation ID in the context.
func WithCorrelationID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKeyCorrelationID, id)
}

// ────────────────────────────────────────────────────────────
// Getters — used by handlers and use cases
// ────────────────────────────────────────────────────────────

// TenantIDFromContext extracts the tenant UUID set by TenantResolver middleware.
// Panics if called outside of an authenticated route — this is intentional:
// unauthenticated routes must never reach code that reads tenant_id.
func TenantIDFromContext(ctx context.Context) uuid.UUID {
	v, ok := ctx.Value(ctxKeyTenantID).(uuid.UUID)
	if !ok {
		panic("middleware: TenantIDFromContext called on unauthenticated context")
	}
	return v
}

// TenantIDFromContextOK returns the tenant UUID and ok=false when the caller
// is a platform-scope user (no tenant binding). Middleware that needs to treat
// both scopes uniformly should use this variant.
func TenantIDFromContextOK(ctx context.Context) (uuid.UUID, bool) {
	v, ok := ctx.Value(ctxKeyTenantID).(uuid.UUID)
	return v, ok
}

// UserIDFromContext extracts the user UUID from context.
func UserIDFromContext(ctx context.Context) uuid.UUID {
	v, ok := ctx.Value(ctxKeyUserID).(uuid.UUID)
	if !ok {
		panic("middleware: UserIDFromContext called on unauthenticated context")
	}
	return v
}

// UserIDFromContextOK returns the user UUID and ok=false when absent.
func UserIDFromContextOK(ctx context.Context) (uuid.UUID, bool) {
	v, ok := ctx.Value(ctxKeyUserID).(uuid.UUID)
	return v, ok
}

// UserRoleFromContext extracts the user's role from context.
func UserRoleFromContext(ctx context.Context) string {
	v, _ := ctx.Value(ctxKeyUserRole).(string)
	return v
}

// CorrelationIDFromContext extracts the correlation ID from context.
// Returns empty string if not set (safe to call anywhere).
func CorrelationIDFromContext(ctx context.Context) string {
	v, _ := ctx.Value(ctxKeyCorrelationID).(string)
	return v
}
