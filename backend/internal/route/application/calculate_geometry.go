package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// CalculateGeometryUseCase recalculates route polyline and estimates (RN-08.4).
type CalculateGeometryUseCase struct {
	repo      domain.RouteRepository
	pickups   domain.PickupPointReader
	client    domain.TenantDestinationReader
	tenantCfg domain.TenantConfigReader
	engine    domain.RoutingEngine
	detail    *RouteDetailBuilder
}

func NewCalculateGeometryUseCase(
	repo domain.RouteRepository,
	pickups domain.PickupPointReader,
	client domain.TenantDestinationReader,
	tenantCfg domain.TenantConfigReader,
	engine domain.RoutingEngine,
	detail *RouteDetailBuilder,
) *CalculateGeometryUseCase {
	return &CalculateGeometryUseCase{
		repo: repo, pickups: pickups, client: client, tenantCfg: tenantCfg, engine: engine, detail: detail,
	}
}

func (uc *CalculateGeometryUseCase) Execute(ctx context.Context, tenantID, routeID uuid.UUID) (RouteDetail, error) {
	rt, err := uc.repo.GetByID(ctx, tenantID, routeID)
	if err != nil {
		return RouteDetail{}, err
	}
	if rt.Status == domain.RouteStatusArchived {
		return RouteDetail{}, &domain.RouteImmutableError{Reason: "archived route cannot be modified"}
	}
	pts, err := uc.pickups.ListActiveOrderedByRoute(ctx, tenantID, routeID)
	if err != nil {
		return RouteDetail{}, err
	}
	if len(pts) == 0 {
		return RouteDetail{}, &domain.NoActivePickupPointsError{}
	}
	lat, lng, cStatus, err := uc.client.GetDestination(ctx, tenantID)
	if err != nil {
		return RouteDetail{}, err
	}
	if cStatus != "active" {
		return RouteDetail{}, &domain.TenantSuspendedError{}
	}
	seq := make([]domain.LatLng, 0, len(pts)+1)
	for _, p := range pts {
		seq = append(seq, domain.LatLng{Lat: p.Lat, Lng: p.Lng})
	}
	seq = append(seq, domain.LatLng{Lat: lat, Lng: lng})

	geom, err := uc.engine.Route(ctx, seq)
	if err != nil {
		return RouteDetail{}, &domain.RoutingEngineUnavailableError{Cause: err}
	}

	cfg, err := uc.tenantCfg.GetConfig(ctx, tenantID)
	if err != nil {
		return RouteDetail{}, err
	}
	clearOverride := geom.DurationMin <= cfg.MaxRouteDurationMin

	if err := uc.repo.UpdateGeometry(ctx, tenantID, routeID, geom.EncodedPolyline, geom.DistanceKm, geom.DurationMin, clearOverride); err != nil {
		return RouteDetail{}, err
	}
	updated, err := uc.repo.GetByID(ctx, tenantID, routeID)
	if err != nil {
		return RouteDetail{}, err
	}
	out, err := uc.detail.Build(ctx, updated, nil)
	if err != nil {
		return RouteDetail{}, err
	}
	if geom.Engine != "" {
		engine := geom.Engine
		out.RoutingEngine = &engine
	}
	return out, nil
}
