package application

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// SnapPickupPointUseCase projects map clicks onto the road network (RN-07.12).
type SnapPickupPointUseCase struct {
	snapper     domain.RoadSnapper
	pickupRepo  domain.PickupPointRepository
	routeReader domain.RouteReader
	tenantCfg   domain.TenantConfigReader
}

func NewSnapPickupPointUseCase(
	snapper domain.RoadSnapper,
	pickupRepo domain.PickupPointRepository,
	routeReader domain.RouteReader,
	tenantCfg domain.TenantConfigReader,
) *SnapPickupPointUseCase {
	return &SnapPickupPointUseCase{
		snapper: snapper, pickupRepo: pickupRepo, routeReader: routeReader, tenantCfg: tenantCfg,
	}
}

type SnapPickupPointInput struct {
	TenantID uuid.UUID
	Lat      float64
	Lng      float64
	RouteID  *uuid.UUID
}

type SnapPickupPointOutput struct {
	Lat           float64
	Lng           float64
	DistanceM     float64
	NearOtherStop bool
}

func (uc *SnapPickupPointUseCase) Execute(ctx context.Context, in SnapPickupPointInput) (*SnapPickupPointOutput, error) {
	if in.Lat < -90 || in.Lat > 90 || in.Lng < -180 || in.Lng > 180 {
		return nil, &domain.ValidationError{Field: "lat", Rule: "range", Message: "invalid coordinates"}
	}
	if !domain.IsUsableCoordinate(in.Lat, in.Lng) {
		return nil, &domain.ValidationError{
			Field: "lat", Rule: "coordinates", Message: "inform valid coordinates (0,0 is not allowed)",
		}
	}
	maxSnapM, err := uc.tenantCfg.GetPickupPointSnapMaxM(ctx, in.TenantID)
	if err != nil {
		return nil, err
	}
	snapped, err := uc.snapper.NearestOnRoad(ctx, in.Lat, in.Lng)
	if err != nil {
		var noRoad *domain.PickupPointNoRoadInRadiusError
		if errors.As(err, &noRoad) && noRoad.MaximumM == 0 {
			noRoad.MaximumM = float64(maxSnapM)
		}
		return nil, err
	}
	if snapped.DistanceM > float64(maxSnapM) {
		return nil, &domain.PickupPointNoRoadInRadiusError{DistanceM: snapped.DistanceM, MaximumM: float64(maxSnapM)}
	}
	out := &SnapPickupPointOutput{
		Lat:       snapped.Lat,
		Lng:       snapped.Lng,
		DistanceM: snapped.DistanceM,
	}
	if in.RouteID != nil {
		if _, _, err := uc.routeReader.GetRouteForPassengerValidation(ctx, in.TenantID, *in.RouteID); err != nil {
			return nil, err
		}
		near, err := uc.detectNearOtherStop(ctx, in.TenantID, *in.RouteID, snapped.Lat, snapped.Lng)
		if err != nil {
			return nil, err
		}
		out.NearOtherStop = near
	}
	return out, nil
}

func (uc *SnapPickupPointUseCase) detectNearOtherStop(ctx context.Context, tenantID, routeID uuid.UUID, lat, lng float64) (bool, error) {
	minM, err := uc.tenantCfg.GetMinStopDistanceM(ctx, tenantID)
	if err != nil {
		return false, err
	}
	if minM <= 0 {
		return false, nil
	}
	existing, err := uc.pickupRepo.ListByRoute(ctx, tenantID, routeID)
	if err != nil {
		return false, err
	}
	click := domain.LatLng{Lat: lat, Lng: lng}
	for _, p := range existing {
		if !domain.IsUsableCoordinate(p.Lat, p.Lng) {
			continue
		}
		if domain.HaversineMeters(click, domain.LatLng{Lat: p.Lat, Lng: p.Lng}) < float64(minM) {
			return true, nil
		}
	}
	return false, nil
}
