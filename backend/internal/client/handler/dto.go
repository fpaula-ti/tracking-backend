package handler

import (
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/client/domain"
)

// ─── Request DTOs ─────────────────────────────────────────────────────────────

type createClientRequest struct {
	Name                string  `json:"name"`
	LegalName           string  `json:"legal_name"`
	Document            string  `json:"document"`
	AddressStreet       string  `json:"address_street"`
	AddressNumber       string  `json:"address_number"`
	AddressComplement   string  `json:"address_complement"`
	AddressNeighborhood string  `json:"address_neighborhood"`
	AddressCity         string  `json:"address_city"`
	AddressState        string  `json:"address_state"`
	AddressZip          string  `json:"address_zip"`
	Lat                 float64 `json:"lat"`
	Lng                 float64 `json:"lng"`
	Phone               string  `json:"phone"`
	Notes               string  `json:"notes"`
}

type updateClientRequest struct {
	Name                string  `json:"name"`
	LegalName           string  `json:"legal_name"`
	Document            string  `json:"document"`
	AddressStreet       string  `json:"address_street"`
	AddressNumber       string  `json:"address_number"`
	AddressComplement   string  `json:"address_complement"`
	AddressNeighborhood string  `json:"address_neighborhood"`
	AddressCity         string  `json:"address_city"`
	AddressState        string  `json:"address_state"`
	AddressZip          string  `json:"address_zip"`
	Lat                 float64 `json:"lat"`
	Lng                 float64 `json:"lng"`
	Phone               string  `json:"phone"`
	Notes               string  `json:"notes"`
}

type patchClientStatusRequest struct {
	Status string `json:"status"`
}

// createRevenueContractRequest covers POST /clients/{id}/revenue-contracts.
// v3.0: carries the initial value (unit_value XOR global_value) and an optional
// list of route_ids that will be bound to the contract on creation.
type createRevenueContractRequest struct {
	Code          string      `json:"code"` // mandatory (RN-03.17)
	Modality      string      `json:"modality"`
	Currency      string      `json:"currency,omitempty"`
	EffectiveFrom string      `json:"effective_from"` // "YYYY-MM-DD"
	UnitValue     *float64    `json:"unit_value,omitempty"`
	GlobalValue   *float64    `json:"global_value,omitempty"`
	RouteIDs                 []uuid.UUID `json:"route_ids,omitempty"`
	Notes                    string      `json:"notes,omitempty"`
	ContractedRouteCount     *int        `json:"contracted_route_count,omitempty"`
	AllowedVehicleCategories []string    `json:"allowed_vehicle_categories,omitempty"`
}

type terminateRevenueContractRequest struct {
	EffectiveUntil string `json:"effective_until"` // "YYYY-MM-DD"; empty → today (UTC)
}

// appendContractVersionRequest covers POST /revenue-contracts/{id}/versions
// (change_type='value_change' only — attach/detach use the coverage endpoints).
type appendContractVersionRequest struct {
	EffectiveFrom string   `json:"effective_from"`
	UnitValue     *float64 `json:"unit_value,omitempty"`
	GlobalValue   *float64 `json:"global_value,omitempty"`
	Notes         string   `json:"notes,omitempty"`
}

// attachRouteCoverageRequest covers POST /revenue-contracts/{id}/coverage.
// Creates a 'route_added' version with a new value and opens coverage.
type attachRouteCoverageRequest struct {
	RouteID       uuid.UUID `json:"route_id"`
	EffectiveFrom string    `json:"effective_from"`
	UnitValue     *float64  `json:"unit_value,omitempty"`
	GlobalValue   *float64  `json:"global_value,omitempty"`
	Notes         string    `json:"notes,omitempty"`
}

// detachRouteCoverageRequest covers DELETE /revenue-contracts/{id}/coverage/{routeId}.
// Creates a 'route_removed' version with a new value and closes coverage.
// Since DELETE has no body in most HTTP clients, the body is optional and fields
// may also arrive via query string (effective_from, unit_value, global_value).
type detachRouteCoverageRequest struct {
	EffectiveFrom string   `json:"effective_from"`
	UnitValue     *float64 `json:"unit_value,omitempty"`
	GlobalValue   *float64 `json:"global_value,omitempty"`
	Notes         string   `json:"notes,omitempty"`
}

// ─── Response DTOs ────────────────────────────────────────────────────────────

type clientResponse struct {
	ID                   uuid.UUID `json:"id"`
	TenantID             uuid.UUID `json:"tenant_id"`
	Name                 string    `json:"name"`
	Slug                 string    `json:"slug"`
	LegalName            string    `json:"legal_name,omitempty"`
	Document             string    `json:"document,omitempty"`
	AddressStreet        string    `json:"address_street"`
	AddressNumber        string    `json:"address_number,omitempty"`
	AddressComplement    string    `json:"address_complement,omitempty"`
	AddressNeighborhood  string    `json:"address_neighborhood,omitempty"`
	AddressCity          string    `json:"address_city"`
	AddressState         string    `json:"address_state"`
	AddressZip           string    `json:"address_zip,omitempty"`
	Lat                  float64   `json:"lat"`
	Lng                  float64   `json:"lng"`
	Phone                string    `json:"phone,omitempty"`
	Notes                string    `json:"notes,omitempty"`
	Status               string    `json:"status"`
	ActiveContractsCount int       `json:"active_contracts_count"`
	HasActiveContract    bool      `json:"has_active_contract"` // derived from ActiveContractsCount > 0 (UI compat)
	ActiveRoutesCount    int       `json:"active_routes_count"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

// clientWithContractsResponse is used by GET /clients/{id} when the caller has
// revenue_contract.values.read. It includes the full list of active contracts
// (N per client, v3.0) alongside the base fields.
type clientWithContractsResponse struct {
	clientResponse
	ActiveContracts []revenueContractResponse `json:"active_contracts,omitempty"`
}

// revenueContractResponse is the DTO for the contract header (v3.0).
// Monetary values live on the latest version (LatestVersion) or on the
// full versions listing; they are NOT on the header.
type revenueContractResponse struct {
	ID             uuid.UUID                       `json:"id"`
	ClientID       uuid.UUID                       `json:"client_id"`
	Code           string                          `json:"code"`
	Modality       string                          `json:"modality"`
	Currency       string                          `json:"currency"`
	EffectiveFrom  string                          `json:"effective_from"`
	EffectiveUntil *string                         `json:"effective_until,omitempty"`
	IsActive       bool                            `json:"is_active"`
	LatestVersion  *revenueContractVersionResponse `json:"latest_version,omitempty"`
	Coverage       []routeCoverageResponse         `json:"coverage,omitempty"`
	ContractedRouteCount     *int                            `json:"contracted_route_count,omitempty"`
	AllowedVehicleCategories []string                        `json:"allowed_vehicle_categories,omitempty"`
	CreatedAt                time.Time                       `json:"created_at"`
	UpdatedAt      time.Time                       `json:"updated_at"`
}

// revenueContractVersionResponse is the DTO for an addendum. Values (unit/global)
// are omitted via omitempty when the caller lacks revenue_contract.values.read.
type revenueContractVersionResponse struct {
	ID            uuid.UUID  `json:"id"`
	ContractID    uuid.UUID  `json:"contract_id"`
	VersionNumber int        `json:"version_number"`
	ChangeType    string     `json:"change_type"`
	EffectiveFrom string     `json:"effective_from"`
	UnitValue     *float64   `json:"unit_value,omitempty"`
	GlobalValue   *float64   `json:"global_value,omitempty"`
	RouteID       *uuid.UUID `json:"route_id,omitempty"`
	Notes         string     `json:"notes,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

type routeCoverageResponse struct {
	ID              uuid.UUID  `json:"id"`
	ContractID      uuid.UUID  `json:"contract_id"`
	RouteID         uuid.UUID  `json:"route_id"`
	ValidFrom       string     `json:"valid_from"`
	ValidUntil      *string    `json:"valid_until,omitempty"`
	IsActive        bool       `json:"is_active"`
	OpenedByVersion uuid.UUID  `json:"opened_by_version"`
	ClosedByVersion *uuid.UUID `json:"closed_by_version,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

type suggestContractCodeResponse struct {
	SuggestedCode string `json:"suggested_code"`
}

// clientPicklistResponse is the lean DTO for GET /clients?picklist=true (dropdowns).
type clientPicklistResponse struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Status string    `json:"status"`
}

func toClientPicklistResponse(c *domain.Client) clientPicklistResponse {
	return clientPicklistResponse{
		ID:     c.ID,
		Name:   c.Name,
		Status: string(c.Status),
	}
}

func toClientResponse(c *domain.Client) clientResponse {
	return clientResponse{
		ID:                   c.ID,
		TenantID:             c.TenantID,
		Name:                 c.Name,
		Slug:                 c.Slug,
		LegalName:            c.LegalName,
		Document:             c.Document,
		AddressStreet:        c.AddressStreet,
		AddressNumber:        c.AddressNumber,
		AddressComplement:    c.AddressComplement,
		AddressNeighborhood:  c.AddressNeighborhood,
		AddressCity:          c.AddressCity,
		AddressState:         c.AddressState,
		AddressZip:           c.AddressZip,
		Lat:                  c.Lat,
		Lng:                  c.Lng,
		Phone:                c.Phone,
		Notes:                c.Notes,
		Status:               string(c.Status),
		ActiveContractsCount: c.ActiveContractsCount,
		HasActiveContract:    c.HasActiveContract(),
		ActiveRoutesCount:    c.ActiveRoutesCount,
		CreatedAt:            c.CreatedAt,
		UpdatedAt:            c.UpdatedAt,
	}
}

// toClientResponseWithOverrides is used when the repository returned a client
// with unpopulated derived counts (GetByID path) — the handler injects them.
func toClientResponseWithOverrides(c *domain.Client, activeContractsCount, activeRoutesCount int) clientResponse {
	r := toClientResponse(c)
	r.ActiveContractsCount = activeContractsCount
	r.HasActiveContract = activeContractsCount > 0
	r.ActiveRoutesCount = activeRoutesCount
	return r
}
