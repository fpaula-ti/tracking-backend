package domain

import (
	"fmt"

	"github.com/google/uuid"
)

// ClientNotFoundError is returned when a client lookup finds no matching record.
type ClientNotFoundError struct{}

func (e *ClientNotFoundError) Error() string { return "client not found" }

// RevenueContractNotFoundError is returned when a contract lookup finds no matching record.
type RevenueContractNotFoundError struct{}

func (e *RevenueContractNotFoundError) Error() string { return "revenue contract not found" }

// DuplicateClientDocumentError is returned when a CNPJ already exists within a tenant.
type DuplicateClientDocumentError struct {
	Document string
}

func (e *DuplicateClientDocumentError) Error() string {
	return fmt.Sprintf("client with document %s already exists in this tenant", e.Document)
}

// DuplicateClientSlugError is returned when a slug already exists within a tenant.
type DuplicateClientSlugError struct {
	Slug string
}

func (e *DuplicateClientSlugError) Error() string {
	return fmt.Sprintf("client with slug %q already exists in this tenant", e.Slug)
}

// InvalidContractValuesError is returned when the value fields don't match the chosen modality (RN-03.8/RN-03.14).
type InvalidContractValuesError struct {
	Modality string
}

func (e *InvalidContractValuesError) Error() string {
	return fmt.Sprintf("invalid contract values for modality %s: closed_contract uses global_value, other modalities use unit_value", e.Modality)
}

// ContractAlreadyTerminatedError is returned when trying to terminate a contract that is already terminated.
type ContractAlreadyTerminatedError struct{}

func (e *ContractAlreadyTerminatedError) Error() string {
	return "contract is already terminated"
}

// InvalidCNPJError is returned when a CNPJ fails format or check-digit validation.
type InvalidCNPJError struct {
	Value string
}

func (e *InvalidCNPJError) Error() string {
	return fmt.Sprintf("invalid CNPJ: %q", e.Value)
}

// ValidationError is returned for field-level input validation failures.
type ValidationError struct {
	Field   string
	Rule    string
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

// ClientTenantInvalidError is returned when tenant_id cannot be persisted
// (e.g. foreign key to tenants), including stale or unknown tenant UUIDs.
type ClientTenantInvalidError struct{}

func (e *ClientTenantInvalidError) Error() string {
	return "tenant is invalid or no longer exists"
}

// ClientInactiveCadastroLockedError is returned on PUT /clients/{id} when the client
// is inactive; reactivate via PATCH /clients/{id}/status before updating cadastro.
type ClientInactiveCadastroLockedError struct{}

func (e *ClientInactiveCadastroLockedError) Error() string {
	return "client cadastro cannot be updated while inactive"
}

// ── v3.0 errors ──────────────────────────────────────────────────────────────

// ModalityNotSupportedError is returned when a modality outside the MVP set is used (RN-03.MVP).
// Maps to HTTP 422 MODALITY_NOT_SUPPORTED.
type ModalityNotSupportedError struct {
	Modality string
}

func (e *ModalityNotSupportedError) Error() string {
	return fmt.Sprintf("modality %q is not supported in the pilot (use closed_contract only)", e.Modality)
}

// ContractImmutableError is returned when a mutable field of the contract header is changed (RN-03.13).
// Maps to HTTP 422 CONTRACT_IMMUTABLE.
type ContractImmutableError struct {
	Field string
}

func (e *ContractImmutableError) Error() string {
	return fmt.Sprintf("contract field %q is immutable; create an addendum instead", e.Field)
}

// RouteAlreadyCoveredError is returned when a route is already part of another active contract (RN-03.12).
// Maps to HTTP 422 ROUTE_ALREADY_COVERED.
type RouteAlreadyCoveredError struct {
	RouteID uuid.UUID
}

func (e *RouteAlreadyCoveredError) Error() string {
	return fmt.Sprintf("route %s is already covered by another active contract", e.RouteID)
}

// RouteNotCoveredByContractError is returned when detaching a route that isn't bound to the contract.
// Maps to HTTP 404 ROUTE_NOT_COVERED_BY_CONTRACT.
type RouteNotCoveredByContractError struct {
	ContractID uuid.UUID
	RouteID    uuid.UUID
}

func (e *RouteNotCoveredByContractError) Error() string {
	return fmt.Sprintf("route %s is not covered by contract %s", e.RouteID, e.ContractID)
}

// AddendumEffectiveFromInvalidError is returned when the addendum's effective_from violates ordering (RN-03.15).
// Maps to HTTP 422 ADDENDUM_EFFECTIVE_FROM_INVALID.
type AddendumEffectiveFromInvalidError struct {
	Reason string
}

func (e *AddendumEffectiveFromInvalidError) Error() string {
	if e.Reason == "" {
		return "addendum effective_from is invalid"
	}
	return "addendum effective_from is invalid: " + e.Reason
}

// AddendumValueRequiredError is returned when an addendum doesn't carry a new value (RN-03.14).
// Maps to HTTP 422 ADDENDUM_VALUE_REQUIRED.
type AddendumValueRequiredError struct{}

func (e *AddendumValueRequiredError) Error() string {
	return "addendum requires a new value (unit_value for fixed_route or global_value for closed_contract)"
}

// AddendumChangeTypeScopeError is returned when the change_type is inconsistent with the other addendum fields (RN-03.14).
// Maps to HTTP 422 ADDENDUM_CHANGE_TYPE_SCOPE.
type AddendumChangeTypeScopeError struct {
	ChangeType string
	Detail     string
}

func (e *AddendumChangeTypeScopeError) Error() string {
	if e.Detail == "" {
		return fmt.Sprintf("addendum scope invalid for change_type %q", e.ChangeType)
	}
	return fmt.Sprintf("addendum scope invalid for change_type %q: %s", e.ChangeType, e.Detail)
}

// DuplicateContractCodeError is returned on unique violation of revenue_contracts.code per tenant.
// Maps to HTTP 422 DUPLICATE_CONTRACT_CODE.
type DuplicateContractCodeError struct {
	Code string
}

func (e *DuplicateContractCodeError) Error() string {
	return fmt.Sprintf("revenue contract code %q already exists for this tenant", e.Code)
}
