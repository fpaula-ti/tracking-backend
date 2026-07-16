// Package domain contains the Client bounded context entities, value objects,
// and repository interfaces. No infrastructure imports are allowed here.
//
// v3.0 changes (see skill module-03-client):
//   - Client gained a mandatory, immutable Slug (used by module 08 to build internal_code).
//   - RevenueContract header no longer carries UnitValue/GlobalValue; those live on RevenueContractVersion.
//   - RevenueContract gained Code (optional, unique per tenant).
//   - A client may have N active contracts simultaneously (RN-03.5 rewritten);
//     route↔contract is 1:1 via RouteCoverage (RN-03.12).
package domain

import (
	"time"

	"github.com/google/uuid"
)

// ClientStatus represents the lifecycle state of a client.
type ClientStatus string

const (
	ClientStatusActive   ClientStatus = "active"
	ClientStatusInactive ClientStatus = "inactive"
)

// Valid reports whether s is a recognised client status.
func (s ClientStatus) Valid() bool {
	return s == ClientStatusActive || s == ClientStatusInactive
}

// Client represents a worksite or factory that is served by transport routes.
type Client struct {
	ID                  uuid.UUID
	TenantID            uuid.UUID
	Name                string
	LegalName           string
	Document            string // CNPJ — 14 digits only (required on write)
	Slug                string // kebab-case a-z0-9; immutable after creation; unique per tenant
	AddressStreet       string
	AddressNumber       string
	AddressComplement   string
	AddressNeighborhood string
	AddressCity         string
	AddressState        string
	AddressZip          string
	Lat                 float64 // decimal degrees [-90, 90]
	Lng                 float64 // decimal degrees [-180, 180]
	Phone               string  // Brazil E.164 digits, prefix 55 (VARCHAR(20))
	Notes               string
	Status              ClientStatus
	CreatedAt           time.Time
	UpdatedAt           time.Time

	// ActiveContractsCount is populated by ClientRepository.List (COUNT revenue_contracts WHERE effective_until IS NULL).
	// With N active contracts allowed per client, this replaces the previous boolean HasActiveContract.
	ActiveContractsCount int

	// ActiveRoutesCount is set by ClientRepository.List: rotas com status='published' para este client.
	ActiveRoutesCount int
}

// HasActiveContract reports whether the client has at least one active contract.
// Derived from ActiveContractsCount for backwards compatibility of callers/tests
// that only care about existence.
func (c *Client) HasActiveContract() bool {
	return c.ActiveContractsCount > 0
}

// NewClient creates a new Client with active status and validates invariants.
func NewClient(
	tenantID uuid.UUID,
	name, legalName, document, slug string,
	addressStreet, addressNumber, addressComplement, addressNeighborhood string,
	addressCity, addressState, addressZip string,
	lat, lng float64,
	notes, phoneRaw string,
) (*Client, error) {
	doc, zip, err := ValidateMandatoryClientFields(
		name, legalName, document,
		addressStreet, addressNumber, addressNeighborhood,
		addressCity, addressState, addressZip,
		lat, lng,
	)
	if err != nil {
		return nil, err
	}

	normalizedSlug, err := ValidateClientSlug(slug)
	if err != nil {
		return nil, err
	}

	phone, err := ParseRequiredBrazilPhone(phoneRaw)
	if err != nil {
		return nil, err
	}

	return &Client{
		ID:                  uuid.New(),
		TenantID:            tenantID,
		Name:                name,
		LegalName:           legalName,
		Document:            doc,
		Slug:                normalizedSlug,
		AddressStreet:       addressStreet,
		AddressNumber:       addressNumber,
		AddressComplement:   addressComplement,
		AddressNeighborhood: addressNeighborhood,
		AddressCity:         addressCity,
		AddressState:        addressState,
		AddressZip:          zip,
		Lat:                 lat,
		Lng:                 lng,
		Phone:               phone,
		Notes:               notes,
		Status:              ClientStatusActive,
	}, nil
}

// RevenueContractModality defines how client revenue is calculated.
// Pilot: API accepts only ModalityClosedContract for new contracts.
// The remaining enum values are preserved in the DB for forward compatibility
// and are rejected at the application boundary with ErrModalityNotSupported.
type RevenueContractModality string

const (
	ModalityFixedRoute     RevenueContractModality = "fixed_route"
	ModalityPerPassenger   RevenueContractModality = "per_passenger"
	ModalityPerKm          RevenueContractModality = "per_km"
	ModalityClosedContract RevenueContractModality = "closed_contract"
)

// Valid reports whether m is a recognised modality (any of the four enum values).
func (m RevenueContractModality) Valid() bool {
	switch m {
	case ModalityFixedRoute, ModalityPerPassenger, ModalityPerKm, ModalityClosedContract:
		return true
	}
	return false
}

// IsMVPSupported reports whether m can be used when creating a contract (pilot: closed_contract only).
func (m RevenueContractModality) IsMVPSupported() bool {
	return m == ModalityClosedContract
}

// RevenueContract is the immutable header of a revenue contract (v3.0).
// Monetary values, coverage and any coverage/value amendment live on
// RevenueContractVersion and RouteCoverage (see entities below).
//
// Mutable fields after creation:
//   - EffectiveUntil (terminate)
//
// Immutable fields (RN-03.13 and RN-03.16): ID, TenantID, ClientID, Modality,
// Currency, EffectiveFrom, Code. Changes to any of these require creating a
// new contract and transferring route coverage.
type RevenueContract struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	ClientID       uuid.UUID
	Code           string // required (NOT NULL), unique per tenant — RN-03.16
	Modality       RevenueContractModality
	Currency       string
	EffectiveFrom  time.Time
	EffectiveUntil *time.Time // NULL = currently active
	CreatedBy                uuid.UUID
	CreatedAt                time.Time
	UpdatedAt                time.Time
	ContractedRouteCount     *int     // closed_contract motor (RN-08.30)
	AllowedVehicleCategories []string // motor RN-08.33; empty = sem restrição
}

// IsActive reports whether the contract is currently active.
func (rc *RevenueContract) IsActive() bool {
	return rc.EffectiveUntil == nil
}

// NewRevenueContract creates the contract header only. Initial version + coverage
// are inserted by the CreateRevenueContract use case in the same transaction.
//
// Invariants enforced here:
//   - modality must be MVP-supported (RN-03.MVP)
//   - code must be non-empty and match the format rules (RN-03.16)
//
// Uniqueness of code per tenant is enforced by the DB and surfaces as
// DuplicateContractCodeError from the repository layer.
func NewRevenueContract(
	tenantID, clientID, createdBy uuid.UUID,
	modality RevenueContractModality,
	code string,
	currency string,
	effectiveFrom time.Time,
) (*RevenueContract, error) {
	if !modality.Valid() {
		return nil, &ValidationError{Field: "modality", Rule: "invalid", Message: "invalid modality"}
	}
	if !modality.IsMVPSupported() {
		return nil, &ModalityNotSupportedError{Modality: string(modality)}
	}
	normalizedCode, err := ValidateContractCode(code)
	if err != nil {
		return nil, err
	}
	if currency == "" {
		currency = "BRL"
	}
	return &RevenueContract{
		ID:            uuid.New(),
		TenantID:      tenantID,
		ClientID:      clientID,
		Code:          normalizedCode,
		Modality:      modality,
		Currency:      currency,
		EffectiveFrom: effectiveFrom.UTC(),
		CreatedBy:     createdBy,
	}, nil
}

// ValidateModalityValue enforces the (unit_value XOR global_value) rule coherent with the modality.
// RN-03.8/RN-03.14: closed_contract → global_value; fixed_route → unit_value.
func ValidateModalityValue(modality RevenueContractModality, unit, global *float64) error {
	if modality == ModalityClosedContract {
		if global == nil || unit != nil {
			return &InvalidContractValuesError{Modality: string(modality)}
		}
		return nil
	}
	// fixed_route (MVP) uses unit_value. per_passenger/per_km historically also did,
	// but the API rejects them with ModalityNotSupportedError before reaching this check.
	if unit == nil || global != nil {
		return &InvalidContractValuesError{Modality: string(modality)}
	}
	return nil
}

// ClientFilter holds filters for listing clients.
type ClientFilter struct {
	TenantID uuid.UUID
	Status   *ClientStatus
	Page     int
	Limit    int
	// Picklist: id/name/slug/status only, ordered by name — for dropdowns (no route/contract aggregates).
	Picklist bool
}

func validateLatLng(lat, lng float64) error {
	if lat < -90 || lat > 90 {
		return &ValidationError{Field: "lat", Rule: "range", Message: "lat must be between -90 and 90"}
	}
	if lng < -180 || lng > 180 {
		return &ValidationError{Field: "lng", Rule: "range", Message: "lng must be between -180 and 180"}
	}
	return nil
}

var validUFCodes = map[string]struct{}{
	"AC": {}, "AL": {}, "AP": {}, "AM": {}, "BA": {}, "CE": {}, "DF": {},
	"ES": {}, "GO": {}, "MA": {}, "MT": {}, "MS": {}, "MG": {}, "PA": {},
	"PB": {}, "PR": {}, "PE": {}, "PI": {}, "RJ": {}, "RN": {}, "RS": {},
	"RO": {}, "RR": {}, "SC": {}, "SP": {}, "SE": {}, "TO": {},
}

func validateAddressState(state string) error {
	if _, ok := validUFCodes[state]; !ok {
		return &ValidationError{Field: "address_state", Rule: "invalid", Message: "address_state must be a valid Brazilian UF code"}
	}
	return nil
}
