package domain

import (
	"context"

	"github.com/google/uuid"
)

// RouteOperationalStatus mirrors routes.operational_status values.
type RouteOperationalStatus string

const (
	RouteOperationalStatusActive          RouteOperationalStatus = "active"
	RouteOperationalStatusInactivePending RouteOperationalStatus = "inactive_pending"
	RouteOperationalStatusInactive        RouteOperationalStatus = "inactive"
)

func (s RouteOperationalStatus) Valid() bool {
	switch s {
	case RouteOperationalStatusActive, RouteOperationalStatusInactivePending, RouteOperationalStatusInactive:
		return true
	}
	return false
}

// RouteOperationalStatusPort mutates routes.operational_status (owned by module 08).
type RouteOperationalStatusPort interface {
	SetOperationalStatus(ctx context.Context, tenantID, routeID uuid.UUID, status RouteOperationalStatus) error
}
