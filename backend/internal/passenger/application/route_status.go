package application

import (
	"context"
	"math"
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

const defaultSpeedKmh = 30.0

// GetPassengerRouteStatusUseCase aggregates passenger route snapshot for module 21 polling.
type GetPassengerRouteStatusUseCase struct {
	passengers domain.PassengerRepository
	pickups    domain.PickupPointRepository
	executions domain.RouteExecutionReader
	positions  domain.VehiclePositionReader
}

func NewGetPassengerRouteStatusUseCase(
	passengers domain.PassengerRepository,
	pickups domain.PickupPointRepository,
	executions domain.RouteExecutionReader,
	positions domain.VehiclePositionReader,
) *GetPassengerRouteStatusUseCase {
	return &GetPassengerRouteStatusUseCase{
		passengers: passengers,
		pickups:    pickups,
		executions: executions,
		positions:  positions,
	}
}

type vehiclePositionJSON struct {
	Lat        float64   `json:"lat"`
	Lng        float64   `json:"lng"`
	RecordedAt time.Time `json:"recorded_at"`
}

type pickupPointJSON struct {
	ID             uuid.UUID `json:"id"`
	Lat            float64   `json:"lat"`
	Lng            float64   `json:"lng"`
	ReferenceName  string    `json:"reference_name"`
}

// PassengerRouteStatus matches contracts/module-07-passenger.yaml PassengerRouteStatusResponse required fields.
type PassengerRouteStatus struct {
	RouteActive          bool                 `json:"route_active"`
	RouteExecutionID     *uuid.UUID           `json:"route_execution_id"`
	RouteExecutionStatus *string              `json:"route_execution_status"`
	Direction            *string              `json:"direction"`
	EffectiveVehicleID   *uuid.UUID           `json:"effective_vehicle_id"`
	CollectionStatus     string               `json:"collection_status"`
	ETAMinutes           *float64             `json:"eta_minutes"`
	PositionStale        bool                 `json:"position_stale"`
	VehiclePosition      *vehiclePositionJSON `json:"vehicle_position"`
	PickupPoint          *pickupPointJSON     `json:"pickup_point"`
}

func (uc *GetPassengerRouteStatusUseCase) Execute(ctx context.Context, tenantID, userID uuid.UUID) (*PassengerRouteStatus, error) {
	p, err := uc.passengers.GetByUserID(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}
	if p.Status != domain.PassengerStatusActive {
		return nil, &domain.PassengerNotFoundError{}
	}

	out := &PassengerRouteStatus{
		RouteActive:      false,
		CollectionStatus: "pending",
		PositionStale:    true,
	}

	if p.PickupPointID == nil || p.RouteID == nil {
		return out, nil
	}

	pp, err := uc.pickups.GetByID(ctx, tenantID, *p.PickupPointID)
	if err != nil {
		return nil, err
	}
	refName := pp.ReferenceName
	out.PickupPoint = &pickupPointJSON{
		ID:            pp.ID,
		Lat:           pp.Lat,
		Lng:           pp.Lng,
		ReferenceName: refName,
	}

	opDate, err := uc.executions.OperationalDateForTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	snap, err := uc.executions.GetActiveForRoute(ctx, tenantID, *p.RouteID, opDate)
	if err != nil {
		return nil, err
	}
	if snap == nil {
		return out, nil
	}

	out.RouteActive = snap.Status == "in_progress" || snap.Status == "interrupted_contingency"
	out.RouteExecutionID = &snap.ID
	status := snap.Status
	out.RouteExecutionStatus = &status
	dir := snap.Direction
	out.Direction = &dir
	out.EffectiveVehicleID = &snap.EffectiveVehicleID

	collection, err := uc.executions.GetPassengerCollectionStatus(ctx, tenantID, snap.ID, p.ID)
	if err != nil {
		return nil, err
	}
	out.CollectionStatus = collection

	pos, err := uc.positions.GetLastPosition(ctx, tenantID, snap.EffectiveVehicleID)
	if err != nil {
		return nil, err
	}
	if pos != nil {
		out.VehiclePosition = &vehiclePositionJSON{
			Lat:        pos.Lat,
			Lng:        pos.Lng,
			RecordedAt: pos.RecordedAt,
		}
		out.PositionStale = time.Since(pos.RecordedAt) > domain.PositionStaleThreshold
		if snap.Status == "in_progress" && collection == "pending" && !out.PositionStale {
			if eta := estimateETAMinutes(pos, pp.Lat, pp.Lng); eta != nil {
				out.ETAMinutes = eta
			}
		}
	}

	return out, nil
}

func estimateETAMinutes(pos *domain.VehiclePositionSnapshot, pickupLat, pickupLng float64) *float64 {
	distKm := haversineKm(pos.Lat, pos.Lng, pickupLat, pickupLng)
	speed := defaultSpeedKmh
	if pos.SpeedKmh != nil && *pos.SpeedKmh > 5 {
		speed = *pos.SpeedKmh
	}
	minutes := math.Ceil(distKm / speed * 60)
	if minutes < 1 {
		minutes = 1
	}
	return &minutes
}

func haversineKm(lat1, lng1, lat2, lng2 float64) float64 {
	const earthRadiusKm = 6371.0
	dLat := (lat2 - lat1) * math.Pi / 180
	dLng := (lng2 - lng1) * math.Pi / 180
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*math.Pi/180)*math.Cos(lat2*math.Pi/180)*math.Sin(dLng/2)*math.Sin(dLng/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadiusKm * c
}
