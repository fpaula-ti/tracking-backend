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
	repo    domain.RouteRepository
	vehicle domain.VehicleReader
	driver  domain.DriverReader
	client  domain.ClientReader
}

func NewCreateRouteUseCase(
	repo domain.RouteRepository,
	vehicle domain.VehicleReader,
	driver domain.DriverReader,
	client domain.ClientReader,
) *CreateRouteUseCase {
	return &CreateRouteUseCase{repo: repo, vehicle: vehicle, driver: driver, client: client}
}

type CreateRouteInput struct {
	TenantID        uuid.UUID
	Name            string
	Code            string
	ClientID        uuid.UUID
	VehicleID       uuid.UUID
	DriverID        uuid.UUID
	ArrivalDeadline string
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
	if err := validateRouteAssignments(ctx, in.TenantID, in.ClientID, in.VehicleID, in.DriverID,
		uc.repo, uc.vehicle, uc.driver, uc.client); err != nil {
		return nil, err
	}
	slug, _, err := uc.client.GetSlugAndStatus(ctx, in.TenantID, in.ClientID)
	if err != nil {
		return nil, err
	}
	seq, err := uc.repo.NextInternalCodeSequence(ctx, in.TenantID, in.ClientID)
	if err != nil {
		return nil, err
	}
	internalCode := fmt.Sprintf("R-%s-%04d", slug, seq)

	rt := &domain.Route{
		ID:                uuid.New(),
		TenantID:          in.TenantID,
		ClientID:          in.ClientID,
		VehicleID:         in.VehicleID,
		DriverID:          in.DriverID,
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
