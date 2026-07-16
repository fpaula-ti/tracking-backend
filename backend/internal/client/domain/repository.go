package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// ClientRepository defines persistence operations for Client entities.
type ClientRepository interface {
	Create(ctx context.Context, c *Client) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Client, error)
	GetBySlug(ctx context.Context, tenantID uuid.UUID, slug string) (*Client, error)
	List(ctx context.Context, filter ClientFilter) ([]Client, int, error)
	Update(ctx context.Context, c *Client) error
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status ClientStatus) (*Client, error)
	HasActiveRoutes(ctx context.Context, tenantID, clientID uuid.UUID) (bool, error)
	// CountPublishedRoutesForClient returns routes with status published for this client (0 if routes table missing).
	CountPublishedRoutesForClient(ctx context.Context, tenantID, clientID uuid.UUID) (int, error)
}

// RevenueContractRepository defines persistence operations for RevenueContract headers.
// v3.0: a client may have N active contracts simultaneously; GetActive returns an
// error "ambiguous active contract" if used on a client with multiple active contracts.
type RevenueContractRepository interface {
	Create(ctx context.Context, rc *RevenueContract) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*RevenueContract, error)
	List(ctx context.Context, tenantID, clientID uuid.UUID, includeHistory bool) ([]RevenueContract, error)
	ListActiveByClient(ctx context.Context, tenantID, clientID uuid.UUID) ([]RevenueContract, error)
	CountActiveByClient(ctx context.Context, tenantID, clientID uuid.UUID) (int, error)
	// Terminate stamps effective_until and bumps updated_at. Repository must leave
	// route coverage untouched; detaching routes is responsibility of the use case.
	Terminate(ctx context.Context, tenantID, id uuid.UUID, effectiveUntil time.Time) error
	HasActiveContract(ctx context.Context, tenantID, clientID uuid.UUID) (bool, error)
}

// RevenueContractVersionRepository persists append-only addendums over RevenueContract.
type RevenueContractVersionRepository interface {
	Append(ctx context.Context, v *RevenueContractVersion) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*RevenueContractVersion, error)
	ListByContract(ctx context.Context, tenantID, contractID uuid.UUID) ([]RevenueContractVersion, error)
	// GetLatest returns the addendum with the highest version_number for the contract.
	GetLatest(ctx context.Context, tenantID, contractID uuid.UUID) (*RevenueContractVersion, error)
	// GetLatestForContracts returns the latest addendum per contract_id in one query (empty slice → empty map).
	GetLatestForContracts(ctx context.Context, tenantID uuid.UUID, contractIDs []uuid.UUID) (map[uuid.UUID]*RevenueContractVersion, error)
	// GetValueActiveOn returns the version_number whose effective_from is the greatest
	// ≤ the given date AND whose change_type is in {'initial','value_change'}.
	// Used to pick the value for a contract on a given day (module 13 reads this too).
	GetValueActiveOn(ctx context.Context, tenantID, contractID uuid.UUID, date time.Time) (*RevenueContractVersion, error)
	// NextVersionNumber returns GetLatest.VersionNumber+1 (or 1 when no version exists yet).
	NextVersionNumber(ctx context.Context, tenantID, contractID uuid.UUID) (int, error)
}

// RouteCoverageRepository persists the route↔contract bindings.
type RouteCoverageRepository interface {
	Open(ctx context.Context, c *RouteCoverage) error
	Close(ctx context.Context, tenantID, coverageID, closedByVersion uuid.UUID, validUntil time.Time) error
	GetActiveForRoute(ctx context.Context, tenantID, routeID uuid.UUID) (*RouteCoverage, error)
	ListActiveByContract(ctx context.Context, tenantID, contractID uuid.UUID) ([]RouteCoverage, error)
	ListByContract(ctx context.Context, tenantID, contractID uuid.UUID, includeHistory bool) ([]RouteCoverage, error)
	// FindActiveByContractAndRoute returns the active coverage row for (contract, route) or nil.
	FindActiveByContractAndRoute(ctx context.Context, tenantID, contractID, routeID uuid.UUID) (*RouteCoverage, error)
}

// ── Cross-module ports ───────────────────────────────────────────────────────

// RouteOperationalStatus is the driver-app visibility flag owned by module 03.
// Module 08 stores it (routes.operational_status) but mutations are performed
// exclusively through this port to keep the module 03 invariants consistent.
type RouteOperationalStatus string

const (
	RouteOperationalStatusActive          RouteOperationalStatus = "active"
	RouteOperationalStatusInactivePending RouteOperationalStatus = "inactive_pending"
	RouteOperationalStatusInactive        RouteOperationalStatus = "inactive"
)

// Valid reports whether s is a recognised operational status.
func (s RouteOperationalStatus) Valid() bool {
	switch s {
	case RouteOperationalStatusActive, RouteOperationalStatusInactivePending, RouteOperationalStatusInactive:
		return true
	}
	return false
}

// RouteOperationalStatusPort lets module 03 mutate routes.operational_status
// (owned by module 08). Adapter implementation lives in module 08.
//
// Contract:
//   - SetOperationalStatus is idempotent: calling twice with the same status
//     is a no-op (but updates operational_status_changed_at only on actual change).
//   - If the route doesn't belong to the tenant, return an error identifiable
//     as cross-tenant (adapter may translate to domain.ClientTenantInvalidError-ish).
//   - It must NOT participate in the database transaction of module 03; the
//     adapter receives a pgx pool and not the tx — this is intentional to keep
//     the two modules decoupled even if module 08 adds constraints later.
type RouteOperationalStatusPort interface {
	SetOperationalStatus(ctx context.Context, tenantID, routeID uuid.UUID, status RouteOperationalStatus) error
}
