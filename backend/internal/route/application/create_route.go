package application

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// CreateRouteUseCase creates a draft route (RN-05.2, RN-06.1, RN-03.3, RN-08.10–08.11).
type CreateRouteUseCase struct {
	repo       domain.RouteRepository
	carrier    domain.CarrierReader
	vehicle    domain.VehicleReader
	driver     domain.DriverReader
	tenantDest domain.TenantDestinationReader
}

func NewCreateRouteUseCase(
	repo domain.RouteRepository,
	carrier domain.CarrierReader,
	vehicle domain.VehicleReader,
	driver domain.DriverReader,
	tenantDest domain.TenantDestinationReader,
) *CreateRouteUseCase {
	return &CreateRouteUseCase{repo: repo, carrier: carrier, vehicle: vehicle, driver: driver, tenantDest: tenantDest}
}

type CreateRouteInput struct {
	TenantID        uuid.UUID
	Name            string
	Code            string
	CarrierID       uuid.UUID
	VehicleID       uuid.UUID
	DriverID        uuid.UUID
	ArrivalDeadline string
	UnitCost        *float64
}

func (uc *CreateRouteUseCase) Execute(ctx context.Context, in CreateRouteInput) (*domain.Route, error) {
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
		uc.repo, uc.carrier, uc.vehicle, uc.driver, uc.tenantDest); err != nil {
		return nil, err
	}
	carrierName, _, err := uc.carrier.GetCarrierNameAndStatus(ctx, in.TenantID, in.CarrierID)
	if err != nil {
		return nil, err
	}
	seq, err := uc.repo.NextInternalCodeSequence(ctx, in.TenantID, in.CarrierID)
	if err != nil {
		return nil, err
	}
	internalCode := fmt.Sprintf("R-%s-%04d", domain.CarrierSlug(carrierName), seq)

	rt := &domain.Route{
		ID:                uuid.New(),
		TenantID:          in.TenantID,
		CarrierID:         in.CarrierID,
		VehicleID:         in.VehicleID,
		DriverID:          in.DriverID,
		UnitCost:          in.UnitCost,
		InternalCode:      internalCode,
		Code:              code,
		Name:              name,
		ArrivalDeadline:   strings.TrimSpace(in.ArrivalDeadline),
		OperationalStatus: domain.OperationalInactive,
		ApprovalStatus:    domain.ApprovalApproved,
		Status:            domain.RouteStatusDraft,
		PublishedVersion:  0,
	}
	if err := uc.repo.Create(ctx, rt); err != nil {
		return nil, err
	}
	return rt, nil
}
