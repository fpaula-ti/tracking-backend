package domain

import (
	"context"

	"github.com/google/uuid"
)

// TenantRepository is the persistence interface for the Tenant context.
// All methods that operate on a single tenant by ID must be tenant-safe:
// this table is the root, so no tenant_id filter is needed here.
type TenantRepository interface {
	// Create persists a new Tenant and its TenantConfig in a single transaction (RN-01.6).
	Create(ctx context.Context, t *Tenant, cfg *TenantConfig) error

	// GetByID returns the tenant with the given id, or ErrTenantNotFound.
	GetByID(ctx context.Context, id uuid.UUID) (*Tenant, error)

	// GetByDocument returns the tenant with the given CNPJ, or ErrTenantNotFound.
	GetByDocument(ctx context.Context, document string) (*Tenant, error)

	// IsNormalizedNameTaken reports whether another tenant already has the same nome fantasia
	// (lower(btrim(name))) — excludeID nil na criação; na atualização exclui o próprio registo.
	IsNormalizedNameTaken(ctx context.Context, name string, excludeID *uuid.UUID) (bool, error)

	// IsNormalizedLegalNameTaken reports whether another tenant already has the same razão social.
	IsNormalizedLegalNameTaken(ctx context.Context, legalName string, excludeID *uuid.UUID) (bool, error)

	// IsSlugTaken reports whether another tenant already uses the slug (globally unique).
	IsSlugTaken(ctx context.Context, slug string, excludeID *uuid.UUID) (bool, error)

	// List returns a page of tenants matching the filter, plus the total count.
	List(ctx context.Context, f TenantFilter) ([]Tenant, int, error)

	// Update persists name, legal_name, email, phone, timezone, destination fields.
	Update(ctx context.Context, t *Tenant) error

	// UpdateStatus transitions the tenant to the given status and returns the updated record.
	UpdateStatus(ctx context.Context, id uuid.UUID, status TenantStatus) (*Tenant, error)

	// GetConfig returns the operational config for the given tenant.
	GetConfig(ctx context.Context, tenantID uuid.UUID) (*TenantConfig, error)

	// UpdateConfig persists updated config values.
	UpdateConfig(ctx context.Context, cfg *TenantConfig) error
}

// TenantReader is a read-only subset of TenantRepository used by the
// shared middleware (tenant resolver) to avoid import cycles between
// platform/middleware and the tenant bounded context.
type TenantReader interface {
	GetByID(ctx context.Context, id uuid.UUID) (*Tenant, error)
}
