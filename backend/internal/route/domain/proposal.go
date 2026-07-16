package domain

import (
	"time"

	"github.com/google/uuid"
)

// RouteGenerationExecutionStatus is persisted on route_generation_executions.status.
type RouteGenerationExecutionStatus string

const (
	RouteGenerationExecutionPending RouteGenerationExecutionStatus = "pending"
	RouteGenerationExecutionClosed  RouteGenerationExecutionStatus = "closed"
)

func (s RouteGenerationExecutionStatus) Valid() bool {
	switch s {
	case RouteGenerationExecutionPending, RouteGenerationExecutionClosed:
		return true
	default:
		return false
	}
}

// RouteGenerationLinkStatus is persisted on route_generation_execution_routes.link_status.
type RouteGenerationLinkStatus string

const (
	RouteGenerationLinkPending  RouteGenerationLinkStatus = "pending"
	RouteGenerationLinkApproved RouteGenerationLinkStatus = "approved"
	RouteGenerationLinkRejected RouteGenerationLinkStatus = "rejected"
)

func (s RouteGenerationLinkStatus) Valid() bool {
	switch s {
	case RouteGenerationLinkPending, RouteGenerationLinkApproved, RouteGenerationLinkRejected:
		return true
	default:
		return false
	}
}

// RouteGenerationExecution is one run of the automatic route engine (module 08).
type RouteGenerationExecution struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	ClientID  *uuid.UUID
	CreatedBy uuid.UUID
	Status    RouteGenerationExecutionStatus
	CreatedAt time.Time
	UpdatedAt time.Time
}

// RouteGenerationRouteLink connects an execution to a proposed route row.
type RouteGenerationRouteLink struct {
	ExecutionID uuid.UUID
	RouteID     uuid.UUID
	LinkStatus  RouteGenerationLinkStatus
	CreatedAt   time.Time
	UpdatedAt   time.Time
}
