package application

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

const warnEmptyPickupPoints = "empty_pickup_points"

// PublishRouteUseCase validates and publishes a route (RN-08.1, RN-08.3, RN-08.5, RN-08.7, RN-08.8).
type PublishRouteUseCase struct {
	repo      domain.RouteRepository
	tenantCfg domain.TenantConfigReader
	vehicle   domain.VehicleReader
	client    domain.TenantDestinationReader
	passenger domain.PassengerReader
	pickups   domain.PickupPointReader
	detail    *RouteDetailBuilder
	audit     auditdomain.Recorder
}

func NewPublishRouteUseCase(
	repo domain.RouteRepository,
	tenantCfg domain.TenantConfigReader,
	vehicle domain.VehicleReader,
	client domain.TenantDestinationReader,
	passenger domain.PassengerReader,
	pickups domain.PickupPointReader,
	detail *RouteDetailBuilder,
	audit auditdomain.Recorder,
) *PublishRouteUseCase {
	return &PublishRouteUseCase{
		repo: repo, tenantCfg: tenantCfg, vehicle: vehicle, client: client, passenger: passenger, pickups: pickups, detail: detail, audit: audit,
	}
}

type PublishRouteOutput struct {
	Detail RouteDetail
}

func (uc *PublishRouteUseCase) Execute(ctx context.Context, tenantID, routeID uuid.UUID) (PublishRouteOutput, error) {
	rt, err := uc.repo.GetByID(ctx, tenantID, routeID)
	if err != nil {
		return PublishRouteOutput{}, err
	}
	if rt.Status == domain.RouteStatusArchived {
		return PublishRouteOutput{}, &domain.RouteImmutableError{Reason: "cannot publish archived route"}
	}
	if rt.EncodedPolyline == nil || *rt.EncodedPolyline == "" {
		return PublishRouteOutput{}, &domain.NoGeometryError{}
	}
	if rt.EstimatedTravelDurationMin == nil {
		return PublishRouteOutput{}, &domain.NoGeometryError{}
	}

	_, _, cStatus, err := uc.client.GetDestination(ctx, tenantID)
	if err != nil {
		return PublishRouteOutput{}, err
	}
	if cStatus != "active" {
		return PublishRouteOutput{}, &domain.TenantSuspendedError{}
	}

	cfg, err := uc.tenantCfg.GetConfig(ctx, tenantID)
	if err != nil {
		return PublishRouteOutput{}, err
	}

	cap, vStatus, err := uc.vehicle.GetVehicleCapacityAndStatus(ctx, tenantID, rt.VehicleID)
	if err != nil {
		return PublishRouteOutput{}, err
	}
	if vStatus != "active" {
		return PublishRouteOutput{}, &domain.VehicleUnavailableError{}
	}
	activeCount, err := uc.passenger.CountActivePassengersForRoute(ctx, tenantID, routeID)
	if err != nil {
		return PublishRouteOutput{}, err
	}
	if activeCount > cap {
		return PublishRouteOutput{}, &domain.CapacityExceededError{Capacity: cap, Passengers: activeCount}
	}

	est := *rt.EstimatedTravelDurationMin
	if est > cfg.MaxRouteDurationMin && !rt.DurationOverrideApproved {
		return PublishRouteOutput{}, &domain.DurationExceedsLimitError{Max: cfg.MaxRouteDurationMin, Estimated: est}
	}

	ordered, err := uc.pickups.ListActiveOrderedByRoute(ctx, tenantID, routeID)
	if err != nil {
		return PublishRouteOutput{}, err
	}
	if len(ordered) == 0 {
		return PublishRouteOutput{}, &domain.NoActivePickupPointsError{}
	}

	perPoint, err := uc.passenger.CountActivePassengersPerPickupPoint(ctx, tenantID, routeID)
	if err != nil {
		return PublishRouteOutput{}, err
	}

	var warnings []string
	for _, p := range ordered {
		if perPoint[p.ID] == 0 {
			warnings = MergeWarnings(warnings, warnEmptyPickupPoints)
			break
		}
	}

	for i := 0; i < len(ordered)-1; i++ {
		d := domain.HaversineMeters(
			domain.LatLng{Lat: ordered[i].Lat, Lng: ordered[i].Lng},
			domain.LatLng{Lat: ordered[i+1].Lat, Lng: ordered[i+1].Lng},
		)
		if d < float64(cfg.MinStopDistanceM) {
			warnings = MergeWarnings(warnings, "min_stop_distance_violation")
		}
	}

	snap := map[string]any{
		"max_route_duration_min":     cfg.MaxRouteDurationMin,
		"default_arrival_buffer_min": cfg.DefaultArrivalBufferMin,
		"min_stop_distance_m":        cfg.MinStopDistanceM,
		"passenger_capacity":         cap,
		"tenant_id":                  rt.TenantID.String(),
		"vehicle_id":                 rt.VehicleID.String(),
		"published_at":               time.Now().UTC().Format(time.RFC3339Nano),
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		return PublishRouteOutput{}, err
	}

	if err := uc.repo.Publish(ctx, tenantID, routeID, raw); err != nil {
		return PublishRouteOutput{}, err
	}
	updated, err := uc.repo.GetByID(ctx, tenantID, routeID)
	if err != nil {
		return PublishRouteOutput{}, err
	}
	d, err := uc.detail.Build(ctx, updated, warnings)
	if err != nil {
		return PublishRouteOutput{}, err
	}
	if uc.audit != nil {
		uid := middleware.UserIDFromContext(ctx)
		role := middleware.UserRoleFromContext(ctx)
		tid := tenantID
		rid := routeID
		diff, _ := json.Marshal(map[string]any{"status": map[string]any{"from": string(rt.Status), "to": string(updated.Status)}})
		uc.audit.Record(ctx, auditdomain.Event{
			TenantID:      &tid,
			ActorUserID:   uid,
			ActorRole:     role,
			Action:        "update",
			EntityType:    "route",
			EntityID:      &rid,
			DiffJSON:      diff,
			CorrelationID: middleware.CorrelationIDFromContext(ctx),
		})
	}
	return PublishRouteOutput{Detail: d}, nil
}
