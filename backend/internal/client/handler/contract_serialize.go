package handler

import (
	"github.com/FlavioVilaca/tracking/internal/client/domain"
)

// atomic permission code seeded in migration 0011 (RN-03.7 / RN-02.8).
const permRevenueContractValuesRead = "revenue_contract.values.read"

// serializeContract maps the RevenueContract header to its HTTP DTO.
// Values and covered routes are carried on the optional LatestVersion/Coverage
// fields — callers should pass them in when available (see hydrateContractsForList
// / hydrateContract in handler.go).
func serializeContract(rc *domain.RevenueContract) revenueContractResponse {
	r := revenueContractResponse{
		ID:            rc.ID,
		ClientID:      rc.ClientID,
		Code:          rc.Code,
		Modality:      string(rc.Modality),
		Currency:      rc.Currency,
		EffectiveFrom: rc.EffectiveFrom.Format("2006-01-02"),
		IsActive:                 rc.IsActive(),
		ContractedRouteCount:     rc.ContractedRouteCount,
		AllowedVehicleCategories: rc.AllowedVehicleCategories,
		CreatedAt:                rc.CreatedAt,
		UpdatedAt:                rc.UpdatedAt,
	}
	if rc.EffectiveUntil != nil {
		s := rc.EffectiveUntil.Format("2006-01-02")
		r.EffectiveUntil = &s
	}
	return r
}

// serializeVersion maps a RevenueContractVersion to its HTTP DTO.
// If canSeeValues is false, unit_value/global_value are omitted (RN-03.7).
func serializeVersion(v *domain.RevenueContractVersion, canSeeValues bool) revenueContractVersionResponse {
	r := revenueContractVersionResponse{
		ID:            v.ID,
		ContractID:    v.ContractID,
		VersionNumber: v.VersionNumber,
		ChangeType:    string(v.ChangeType),
		EffectiveFrom: v.EffectiveFrom.Format("2006-01-02"),
		RouteID:       v.RouteID,
		Notes:         v.Notes,
		CreatedAt:     v.CreatedAt,
	}
	if canSeeValues {
		r.UnitValue = v.UnitValue
		r.GlobalValue = v.GlobalValue
	}
	return r
}

func serializeCoverage(c *domain.RouteCoverage) routeCoverageResponse {
	r := routeCoverageResponse{
		ID:              c.ID,
		ContractID:      c.ContractID,
		RouteID:         c.RouteID,
		ValidFrom:       c.ValidFrom.Format("2006-01-02"),
		IsActive:        c.IsActive(),
		OpenedByVersion: c.OpenedByVersion,
		ClosedByVersion: c.ClosedByVersion,
		CreatedAt:       c.CreatedAt,
	}
	if c.ValidUntil != nil {
		s := c.ValidUntil.Format("2006-01-02")
		r.ValidUntil = &s
	}
	return r
}
