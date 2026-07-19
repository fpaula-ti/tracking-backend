package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

// PatchVehicleStatusInput changes cadastral status (active/inactive).
type PatchVehicleStatusInput struct {
	TenantID  uuid.UUID
	VehicleID uuid.UUID
	Status    domain.VehicleStatus
}

// PatchVehicleStatusOutput returns the vehicle after status change plus warnings.
type PatchVehicleStatusOutput struct {
	Vehicle                 *domain.Vehicle
	Warnings                []string
	ActivePlannedRouteCount int
}

// PatchVehicleStatusUseCase applies cadastral soft-delete/reactivation (RN-05.8).
type PatchVehicleStatusUseCase struct {
	repo domain.Repository
}

// NewPatchVehicleStatusUseCase constructs the use case.
func NewPatchVehicleStatusUseCase(repo domain.Repository) *PatchVehicleStatusUseCase {
	return &PatchVehicleStatusUseCase{repo: repo}
}

// Execute validates status and updates the vehicle row (no history table).
func (uc *PatchVehicleStatusUseCase) Execute(ctx context.Context, in PatchVehicleStatusInput) (PatchVehicleStatusOutput, error) {
	if !in.Status.Valid() {
		return PatchVehicleStatusOutput{}, &domain.ValidationError{Field: "status", Rule: "invalid", Message: "invalid status value"}
	}

	cur, err := uc.repo.GetByID(ctx, in.TenantID, in.VehicleID)
	if err != nil {
		return PatchVehicleStatusOutput{}, err
	}

	n, err := uc.repo.CountActivePlannedRoutes(ctx, in.TenantID, in.VehicleID)
	if err != nil {
		return PatchVehicleStatusOutput{}, err
	}

	if cur.Status == in.Status {
		return PatchVehicleStatusOutput{Vehicle: cur, ActivePlannedRouteCount: n}, nil
	}

	if err := uc.repo.UpdateStatus(ctx, in.TenantID, in.VehicleID, in.Status); err != nil {
		return PatchVehicleStatusOutput{}, err
	}

	cur, err = uc.repo.GetByID(ctx, in.TenantID, in.VehicleID)
	if err != nil {
		return PatchVehicleStatusOutput{}, err
	}

	var warnings []string
	if in.Status == domain.VehicleStatusInactive && n > 0 {
		warnings = append(warnings, "vehicle_has_planned_routes")
	}

	return PatchVehicleStatusOutput{Vehicle: cur, Warnings: warnings, ActivePlannedRouteCount: n}, nil
}
