package application

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// UpdateRouteUseCase replaces route fields (PUT).
type UpdateRouteUseCase struct {
	repo    domain.RouteRepository
	carrier domain.CarrierReader
	vehicle domain.VehicleReader
	driver  domain.DriverReader
	client  domain.TenantDestinationReader
}

func NewUpdateRouteUseCase(
	repo domain.RouteRepository,
	carrier domain.CarrierReader,
	vehicle domain.VehicleReader,
	driver domain.DriverReader,
	client domain.TenantDestinationReader,
) *UpdateRouteUseCase {
	return &UpdateRouteUseCase{repo: repo, carrier: carrier, vehicle: vehicle, driver: driver, client: client}
}

type UpdateRouteInput struct {
	TenantID        uuid.UUID
	ID              uuid.UUID
	Name            string
	Code            string
	CarrierID       uuid.UUID
	VehicleID       uuid.UUID
	DriverID        uuid.UUID
	ArrivalDeadline string
	UnitCost        *float64
}

func (uc *UpdateRouteUseCase) Execute(ctx context.Context, in UpdateRouteInput) (*domain.Route, error) {
	cur, err := uc.repo.GetByID(ctx, in.TenantID, in.ID)
	if err != nil {
		return nil, err
	}
	if cur.Status == domain.RouteStatusArchived {
		return nil, &domain.RouteImmutableError{Reason: "archived route cannot be modified"}
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, &domain.ValidationError{Field: "name", Rule: "required", Message: "name is required"}
	}
	code := strings.TrimSpace(in.Code)
	if code == "" {
		return nil, &domain.RouteCodeRequiredError{}
	}
	if in.CarrierID == uuid.Nil {
		return nil, &domain.ValidationError{Field: "carrier_id", Rule: "required", Message: "carrier_id is required"}
	}
	if in.UnitCost != nil && *in.UnitCost < 0 {
		return nil, &domain.ValidationError{Field: "unit_cost", Rule: "min", Message: "unit_cost must be >= 0"}
	}
	if err := validateRouteAssignments(ctx, in.TenantID, in.CarrierID, in.VehicleID, in.DriverID,
		uc.repo, uc.carrier, uc.vehicle, uc.driver, uc.client); err != nil {
		return nil, err
	}
	cur.Name = name
	cur.Code = code
	cur.CarrierID = in.CarrierID
	cur.VehicleID = in.VehicleID
	cur.DriverID = in.DriverID
	cur.ArrivalDeadline = strings.TrimSpace(in.ArrivalDeadline)
	cur.UnitCost = in.UnitCost
	if err := uc.repo.Update(ctx, cur); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, in.TenantID, in.ID)
}
