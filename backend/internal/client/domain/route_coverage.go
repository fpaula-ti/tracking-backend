package domain

import (
	"time"

	"github.com/google/uuid"
)

// RouteCoverage binds a route to a revenue contract over a date interval.
// Invariant (RN-03.12): for any tenant_id+route_id there is at most ONE row
// with ValidUntil == nil at any time. This is enforced in the database via
// the partial unique index uq_route_coverage_active and must be preserved
// by the repositories/use cases.
type RouteCoverage struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	ContractID      uuid.UUID
	RouteID         uuid.UUID
	ValidFrom       time.Time
	ValidUntil      *time.Time // NULL = currently active
	OpenedByVersion uuid.UUID
	ClosedByVersion *uuid.UUID
	CreatedAt       time.Time
}

// IsActive reports whether this coverage row is currently active.
func (c *RouteCoverage) IsActive() bool {
	return c.ValidUntil == nil
}

// NewRouteCoverage creates a freshly-opened coverage row.
// The route_id uniqueness across active coverages must be checked by the repository
// (partial unique index) or by pre-flight use-case logic.
func NewRouteCoverage(
	tenantID, contractID, routeID, openedByVersion uuid.UUID,
	validFrom time.Time,
) *RouteCoverage {
	return &RouteCoverage{
		ID:              uuid.New(),
		TenantID:        tenantID,
		ContractID:      contractID,
		RouteID:         routeID,
		ValidFrom:       validFrom.UTC().Truncate(24 * time.Hour),
		OpenedByVersion: openedByVersion,
	}
}
