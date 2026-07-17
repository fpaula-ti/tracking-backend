// Package domain contains the Tenant bounded context entities, value objects,
// and repository interfaces. No infrastructure imports are allowed here.
package domain

import (
	"time"

	"github.com/google/uuid"
)

// TenantStatus represents the lifecycle state of a tenant.
type TenantStatus string

const (
	TenantStatusActive    TenantStatus = "active"
	TenantStatusSuspended TenantStatus = "suspended"
)

// Valid reports whether s is a recognised tenant status.
func (s TenantStatus) Valid() bool {
	return s == TenantStatusActive || s == TenantStatusSuspended
}

// AllowedTenantStatuses returns the status strings accepted by PATCH /tenants/{id}/status (RN-01.7, dados DDL).
func AllowedTenantStatuses() []string {
	return []string{string(TenantStatusActive), string(TenantStatusSuspended)}
}

// Tenant is a factory/industry served by transport routes (not a transportation company).
// It is the isolation root: every business table references tenant_id.
type Tenant struct {
	ID                  uuid.UUID
	Name                string
	LegalName           string
	Document            string // CNPJ — 14 digits only, no formatting
	Email               string
	Phone               string
	Slug                string // kebab-case; immutable after creation; globally unique
	AddressStreet       string
	AddressNumber       string
	AddressComplement   string
	AddressNeighborhood string
	AddressCity         string  // factory address city
	AddressState        string  // factory address UF
	AddressZip          string  // CEP — 8 digits
	Lat                 float64 // factory destination latitude
	Lng                 float64 // factory destination longitude
	Notes               string
	Status              TenantStatus
	Timezone            string // IANA timezone string (Brazil allowlist at API boundary)
	IbgeMunicipioID     int    // FK → ibge_municipios.codigo_ibge
	IbgeMunicipioName   string // nome do município IBGE (JOIN)
	IbgeUF              string // UF do município IBGE (JOIN)
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// IsActive reports whether the tenant is in the active state.
func (t *Tenant) IsActive() bool {
	return t.Status == TenantStatusActive
}

// TenantConfig holds operational parameter defaults for a tenant.
// Child modules (routes, telemetry) read these values; they do not replicate columns.
type TenantConfig struct {
	ID                      uuid.UUID
	TenantID                uuid.UUID
	MaxRouteDurationMin     int // 30–480
	DefaultArrivalBufferMin int // 0–120
	MinStopDistanceM        int // 0–5000
	GPSIntervalRouteS       int // 5–60
	GPSIntervalIdleS        int // 10–120
	UpdatedAt               time.Time
}

// DefaultTenantConfig returns a TenantConfig with platform defaults for the given tenant.
func DefaultTenantConfig(tenantID uuid.UUID) TenantConfig {
	return TenantConfig{
		ID:                      uuid.New(),
		TenantID:                tenantID,
		MaxRouteDurationMin:     120,
		DefaultArrivalBufferMin: 30,
		MinStopDistanceM:        100,
		GPSIntervalRouteS:       10,
		GPSIntervalIdleS:        30,
		UpdatedAt:               time.Now().UTC(),
	}
}

// TenantFilter holds optional filters for listing tenants.
type TenantFilter struct {
	Status *TenantStatus // nil = all statuses
	Page   int
	Limit  int
}
