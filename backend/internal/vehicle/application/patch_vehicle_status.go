package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

// PatchVehicleStatusInput changes operational status with audit fields.
type PatchVehicleStatusInput struct {
	TenantID  uuid.UUID
	VehicleID uuid.UUID
	UserID    uuid.UUID
	Status    domain.VehicleStatus
	Reason    *string
	Notes     *string
}

// PatchVehicleStatusOutput returns the vehicle after transition plus warnings.
type PatchVehicleStatusOutput struct {
	Vehicle                 *domain.Vehicle
	Warnings                []string
	ActivePlannedRouteCount int
}

// PatchVehicleStatusUseCase applies status transitions with immutable history (RN-05.11).
type PatchVehicleStatusUseCase struct {
	repo domain.Repository
}

// NewPatchVehicleStatusUseCase constructs the use case.
func NewPatchVehicleStatusUseCase(repo domain.Repository) *PatchVehicleStatusUseCase {
	return &PatchVehicleStatusUseCase{repo: repo}
}

// Execute validates transition, writes history + vehicle row, and adds maintenance warnings (RN-05.9).
func (uc *PatchVehicleStatusUseCase) Execute(ctx context.Context, in PatchVehicleStatusInput) (PatchVehicleStatusOutput, error) {
	if !in.Status.Valid() {
		return PatchVehicleStatusOutput{}, &domain.ValidationError{Field: "status", Rule: "invalid", Message: "invalid status value"}
	}

	cur, err := uc.repo.GetByID(ctx, in.TenantID, in.VehicleID)
	if err != nil {
		return PatchVehicleStatusOutput{}, err
	}

	if cur.Status == in.Status {
		n, _ := uc.repo.CountActivePlannedRoutes(ctx, in.TenantID, in.VehicleID)
		return PatchVehicleStatusOutput{Vehicle: cur, ActivePlannedRouteCount: n}, nil
	}

	if err := domain.ValidateStatusTransition(cur.Status, in.Status); err != nil {
		return PatchVehicleStatusOutput{}, err
	}

	if err := uc.repo.UpdateStatusWithHistory(ctx, in.TenantID, in.VehicleID, in.Status, in.UserID, in.Reason, in.Notes); err != nil {
		return PatchVehicleStatusOutput{}, err
	}

	cur, err = uc.repo.GetByID(ctx, in.TenantID, in.VehicleID)
	if err != nil {
		return PatchVehicleStatusOutput{}, err
	}

	n, err := uc.repo.CountActivePlannedRoutes(ctx, in.TenantID, in.VehicleID)
	if err != nil {
		return PatchVehicleStatusOutput{}, err
	}

	var warnings []string
	if in.Status == domain.VehicleStatusMaintenance && n > 0 {
		warnings = append(warnings, "vehicle_has_planned_routes")
	}

	return PatchVehicleStatusOutput{Vehicle: cur, Warnings: warnings, ActivePlannedRouteCount: n}, nil
}
