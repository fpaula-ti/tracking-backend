package application

import (
	"context"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// RouteDetailBuilder loads computed fields for a route row.
type RouteDetailBuilder struct {
	tenantCfg domain.TenantConfigReader
	vehicle   domain.VehicleReader
	passenger domain.PassengerReader
	pickups   domain.PickupPointReader
}

func NewRouteDetailBuilder(
	tenantCfg domain.TenantConfigReader,
	vehicle domain.VehicleReader,
	passenger domain.PassengerReader,
	pickups domain.PickupPointReader,
) *RouteDetailBuilder {
	return &RouteDetailBuilder{
		tenantCfg: tenantCfg,
		vehicle:   vehicle,
		passenger: passenger,
		pickups:   pickups,
	}
}

func (b *RouteDetailBuilder) Build(ctx context.Context, rt *domain.Route, extraWarnings []string) (RouteDetail, error) {
	var out RouteDetail
	out.Route = *rt
	out.Warnings = append([]string(nil), extraWarnings...)

	cap, _, err := b.vehicle.GetVehicleCapacityAndStatus(ctx, rt.TenantID, rt.VehicleID)
	if err != nil {
		return out, err
	}
	out.VehiclePassengerCapacity = cap

	active, err := b.passenger.CountActivePassengersForRoute(ctx, rt.TenantID, rt.ID)
	if err != nil {
		return out, err
	}
	out.ActivePassengerCount = active

	ppCount, err := b.pickups.CountPickupPointsByRoute(ctx, rt.TenantID, rt.ID)
	if err != nil {
		return out, err
	}
	out.PickupPointCount = ppCount

	out.CapacityRemaining = cap - active
	if out.CapacityRemaining < 0 {
		out.CapacityRemaining = 0
	}
	out.CapacityOK = active <= cap

	cfg, err := b.tenantCfg.GetConfig(ctx, rt.TenantID)
	if err != nil {
		return out, err
	}
	est := 0
	if rt.EstimatedTravelDurationMin != nil {
		est = *rt.EstimatedTravelDurationMin
	}
	out.DurationOK = est <= cfg.MaxRouteDurationMin || rt.DurationOverrideApproved

	out.IsOperable = rt.Status == domain.RouteStatusPublished &&
		rt.OperationalStatus == domain.OperationalActive &&
		rt.ApprovalStatus == domain.ApprovalApproved
	out.HasActiveContract = rt.OperationalStatus != domain.OperationalInactive

	return out, nil
}

// MergeWarnings appends non-duplicate warning codes.
func MergeWarnings(dst []string, code string) []string {
	for _, w := range dst {
		if w == code {
			return dst
		}
	}
	return append(dst, code)
}
