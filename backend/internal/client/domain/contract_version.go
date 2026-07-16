package domain

import (
	"time"

	"github.com/google/uuid"
)

// ContractChangeType is persisted in revenue_contract_versions.change_type.
// 'initial' is version 1 at contract creation; the remaining values describe
// the nature of the addendum (RN-03.13/RN-03.14).
type ContractChangeType string

const (
	ChangeTypeInitial      ContractChangeType = "initial"
	ChangeTypeValueChange  ContractChangeType = "value_change"
	ChangeTypeRouteAdded   ContractChangeType = "route_added"
	ChangeTypeRouteRemoved ContractChangeType = "route_removed"
)

// Valid reports whether ct is a recognised change type.
func (ct ContractChangeType) Valid() bool {
	switch ct {
	case ChangeTypeInitial, ChangeTypeValueChange, ChangeTypeRouteAdded, ChangeTypeRouteRemoved:
		return true
	}
	return false
}

// InvolvesRoute reports whether this change type requires RouteID to be set (RN-03.14).
func (ct ContractChangeType) InvolvesRoute() bool {
	return ct == ChangeTypeRouteAdded || ct == ChangeTypeRouteRemoved
}

// RevenueContractVersion is an append-only addendum over a RevenueContract.
// Every version carries the value that becomes effective from EffectiveFrom.
// The combination (UnitValue XOR GlobalValue) must match the contract modality
// (enforced by ValidateModalityValue + domain invariants).
type RevenueContractVersion struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	ContractID    uuid.UUID
	VersionNumber int
	ChangeType    ContractChangeType
	EffectiveFrom time.Time
	UnitValue     *float64
	GlobalValue   *float64
	RouteID       *uuid.UUID // required when ChangeType ∈ {route_added, route_removed}
	Notes         string
	CreatedBy     uuid.UUID
	CreatedAt     time.Time
}

// NewRevenueContractVersion creates a new version (addendum) with invariants:
//   - ChangeType must be valid and consistent with RouteID (RN-03.14).
//   - Value (unit XOR global) must be provided and coherent with the contract modality (RN-03.8/RN-03.14).
//   - VersionNumber ≥ 1; EffectiveFrom is truncated to day.
//
// Temporal ordering (strictly > previous version's EffectiveFrom and ≥ contract.EffectiveFrom)
// is validated in the use case before persisting, because it requires repository access.
func NewRevenueContractVersion(
	tenantID, contractID, createdBy uuid.UUID,
	versionNumber int,
	changeType ContractChangeType,
	effectiveFrom time.Time,
	modality RevenueContractModality,
	unitValue, globalValue *float64,
	routeID *uuid.UUID,
	notes string,
) (*RevenueContractVersion, error) {
	if !changeType.Valid() {
		return nil, &ValidationError{Field: "change_type", Rule: "invalid", Message: "invalid change type"}
	}
	if versionNumber < 1 {
		return nil, &ValidationError{Field: "version_number", Rule: "range", Message: "version_number must be >= 1"}
	}
	if changeType.InvolvesRoute() && routeID == nil {
		return nil, &AddendumChangeTypeScopeError{ChangeType: string(changeType), Detail: "route_id is required"}
	}
	if !changeType.InvolvesRoute() && routeID != nil {
		return nil, &AddendumChangeTypeScopeError{ChangeType: string(changeType), Detail: "route_id must be null"}
	}
	if unitValue == nil && globalValue == nil {
		return nil, &AddendumValueRequiredError{}
	}
	if err := ValidateModalityValue(modality, unitValue, globalValue); err != nil {
		return nil, err
	}

	return &RevenueContractVersion{
		ID:            uuid.New(),
		TenantID:      tenantID,
		ContractID:    contractID,
		VersionNumber: versionNumber,
		ChangeType:    changeType,
		EffectiveFrom: effectiveFrom.UTC().Truncate(24 * time.Hour),
		UnitValue:     unitValue,
		GlobalValue:   globalValue,
		RouteID:       routeID,
		Notes:         notes,
		CreatedBy:     createdBy,
	}, nil
}
