package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// RouteStatus is persisted in routes.status.
type RouteStatus string

const (
	RouteStatusDraft     RouteStatus = "draft"
	RouteStatusPublished RouteStatus = "published"
	RouteStatusArchived  RouteStatus = "archived"
)

func (s RouteStatus) Valid() bool {
	switch s {
	case RouteStatusDraft, RouteStatusPublished, RouteStatusArchived:
		return true
	default:
		return false
	}
}

// OperationalStatus is persisted in routes.operational_status (v3.0).
// Mutations are performed exclusively via RouteOperationalStatusPort (module 03) + worker.
type OperationalStatus string

const (
	OperationalInactive        OperationalStatus = "inactive"
	OperationalActive          OperationalStatus = "active"
	OperationalInactivePending OperationalStatus = "inactive_pending"
)

func (s OperationalStatus) Valid() bool {
	switch s {
	case OperationalInactive, OperationalActive, OperationalInactivePending:
		return true
	default:
		return false
	}
}

// ApprovalStatus is persisted in routes.approval_status (Proposta de Rota vs aprovado).
type ApprovalStatus string

const (
	ApprovalApproved         ApprovalStatus = "approved"
	ApprovalAwaitingApproval ApprovalStatus = "awaiting_approval"
)

func (s ApprovalStatus) Valid() bool {
	switch s {
	case ApprovalApproved, ApprovalAwaitingApproval:
		return true
	default:
		return false
	}
}

// Route is the tenant-scoped route aggregate (module 08).
type Route struct {
	ID                         uuid.UUID
	TenantID                   uuid.UUID
	CarrierID                  uuid.UUID
	VehicleID                  uuid.UUID
	DriverID                   uuid.UUID
	UnitCost                   *float64
	InternalCode               string
	Code                       string
	Name                       string
	ArrivalDeadline            string // HH:MM wall clock (same semantics as PostgreSQL TIME)
	OperationalStatus          OperationalStatus
	OperationalStatusChangedAt time.Time
	EncodedPolyline            *string
	EstimatedDistanceKm        *float64
	EstimatedTravelDurationMin *int
	GeometryCalculatedAt       *time.Time
	Status                     RouteStatus
	ApprovalStatus             ApprovalStatus
	PublishedVersion           int
	LastPublishedAt            *time.Time
	ParametersSnapshot         json.RawMessage
	DurationOverrideApproved   bool
	DurationOverrideApprovedBy *uuid.UUID
	DurationOverrideApprovedAt *time.Time
	CreatedAt                  time.Time
	UpdatedAt                  time.Time
}

// RouteFilter drives tenant-scoped listing.
type RouteFilter struct {
	TenantID          uuid.UUID
	CarrierID         *uuid.UUID
	Status            *RouteStatus
	OperationalStatus *OperationalStatus
	ApprovalStatus    *ApprovalStatus
	VehicleID         *uuid.UUID
	DriverID          *uuid.UUID
	Search            string
	Page              int
	Limit             int
}

// TenantConfigValues holds tenant_configs fields used by route validation (módulo 01).
type TenantConfigValues struct {
	MaxRouteDurationMin     int
	DefaultArrivalBufferMin int
	MinStopDistanceM        int
}

// LatLng is a geographic coordinate pair.
type LatLng struct {
	Lat float64
	Lng float64
}

// RoutePickupStop is an ordered active pickup point on a route (module 07).
type RoutePickupStop struct {
	ID  uuid.UUID
	Lat float64
	Lng float64
}

// PendingRoute is a route row eligible for the inactive_pending → inactive worker.
type PendingRoute struct {
	TenantID uuid.UUID
	RouteID  uuid.UUID
}

// RequireOperableForExecutionStart enforces module 09 preconditions (RN-08 + guarda Proposta de Rota).
func (r *Route) RequireOperableForExecutionStart() error {
	if r.ApprovalStatus != ApprovalApproved {
		return &RouteNotOperableError{Reason: "awaiting_approval"}
	}
	if r.Status != RouteStatusPublished {
		return &RouteNotOperableError{Reason: "not_published"}
	}
	if r.OperationalStatus != OperationalActive {
		return &RouteNotOperableError{Reason: "not_operationally_active"}
	}
	return nil
}
