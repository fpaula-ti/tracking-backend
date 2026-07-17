package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// ApproveDurationOverrideUseCase records RN-08.3 approval when duration exceeds tenant max.
type ApproveDurationOverrideUseCase struct {
	repo      domain.RouteRepository
	client    domain.TenantDestinationReader
	tenantCfg domain.TenantConfigReader
	detail    *RouteDetailBuilder
}

func NewApproveDurationOverrideUseCase(
	repo domain.RouteRepository,
	client domain.TenantDestinationReader,
	tenantCfg domain.TenantConfigReader,
	detail *RouteDetailBuilder,
) *ApproveDurationOverrideUseCase {
	return &ApproveDurationOverrideUseCase{repo: repo, client: client, tenantCfg: tenantCfg, detail: detail}
}

func (uc *ApproveDurationOverrideUseCase) Execute(ctx context.Context, tenantID, routeID, approverUserID uuid.UUID) (RouteDetail, error) {
	rt, err := uc.repo.GetByID(ctx, tenantID, routeID)
	if err != nil {
		return RouteDetail{}, err
	}
	if rt.EncodedPolyline == nil || *rt.EncodedPolyline == "" {
		return RouteDetail{}, &domain.NoGeometryError{}
	}
	if rt.EstimatedTravelDurationMin == nil {
		return RouteDetail{}, &domain.NoGeometryError{}
	}
	_, _, cStatus, err := uc.client.GetDestination(ctx, tenantID)
	if err != nil {
		return RouteDetail{}, err
	}
	if cStatus != "active" {
		return RouteDetail{}, &domain.TenantSuspendedError{}
	}
	cfg, err := uc.tenantCfg.GetConfig(ctx, tenantID)
	if err != nil {
		return RouteDetail{}, err
	}
	if *rt.EstimatedTravelDurationMin <= cfg.MaxRouteDurationMin {
		return RouteDetail{}, &domain.DurationOverrideNotNeededError{}
	}
	if err := uc.repo.ApproveDurationOverride(ctx, tenantID, routeID, approverUserID); err != nil {
		return RouteDetail{}, err
	}
	updated, err := uc.repo.GetByID(ctx, tenantID, routeID)
	if err != nil {
		return RouteDetail{}, err
	}
	return uc.detail.Build(ctx, updated, nil)
}
