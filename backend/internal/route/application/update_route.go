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
	vehicle domain.VehicleReader
	driver  domain.DriverReader
	client  domain.TenantDestinationReader
}

func NewUpdateRouteUseCase(
	repo domain.RouteRepository,
	vehicle domain.VehicleReader,
	driver domain.DriverReader,
	client domain.TenantDestinationReader,
) *UpdateRouteUseCase {
	return &UpdateRouteUseCase{repo: repo, vehicle: vehicle, driver: driver, client: client}
}

type UpdateRouteInput struct {
	TenantID        uuid.UUID
	ID              uuid.UUID
	Name            string
	Code            string
	VehicleID       uuid.UUID
	DriverID        uuid.UUID
	ArrivalDeadline string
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
	if err := validateRouteAssignments(ctx, in.TenantID, in.VehicleID, in.DriverID,
		uc.repo, uc.vehicle, uc.driver, uc.client); err != nil {
		return nil, err
	}
	cur.Name = name
	cur.Code = code
	cur.VehicleID = in.VehicleID
	cur.DriverID = in.DriverID
	cur.ArrivalDeadline = strings.TrimSpace(in.ArrivalDeadline)
	if err := uc.repo.Update(ctx, cur); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, in.TenantID, in.ID)
}
