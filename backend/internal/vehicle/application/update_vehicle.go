package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

// UpdateVehicleInput holds mutable vehicle fields.
type UpdateVehicleInput struct {
	TenantID          uuid.UUID
	ID                uuid.UUID
	CarrierID         uuid.UUID
	LicensePlate      string
	InternalCode      *string
	Brand             *string
	Model             *string
	ManufactureYear   *int
	PassengerCapacity int
	VehicleCategory   *string
	Notes             *string
}

// UpdateVehicleOutput returns the updated vehicle and optional warnings.
type UpdateVehicleOutput struct {
	Vehicle  *domain.Vehicle
	Warnings []string
}

// UpdateVehicleUseCase updates vehicle fields without changing status via PUT.
type UpdateVehicleUseCase struct {
	repo domain.Repository
}

// NewUpdateVehicleUseCase constructs the use case.
func NewUpdateVehicleUseCase(repo domain.Repository) *UpdateVehicleUseCase {
	return &UpdateVehicleUseCase{repo: repo}
}

// Execute validates, applies capacity warning when routes exist, and persists.
func (uc *UpdateVehicleUseCase) Execute(ctx context.Context, in UpdateVehicleInput) (UpdateVehicleOutput, error) {
	cur, err := uc.repo.GetByID(ctx, in.TenantID, in.ID)
	if err != nil {
		return UpdateVehicleOutput{}, err
	}

	if in.CarrierID == uuid.Nil {
		return UpdateVehicleOutput{}, &domain.ValidationError{Field: "carrier_id", Rule: "required", Message: "carrier_id is required"}
	}
	carrierStatus, err := uc.repo.GetCarrierInTenant(ctx, in.TenantID, in.CarrierID)
	if err != nil {
		return UpdateVehicleOutput{}, err
	}

	norm := domain.NormalizeLicensePlate(in.LicensePlate)
	if err := domain.ValidateLicensePlate(norm); err != nil {
		return UpdateVehicleOutput{}, err
	}
	if in.PassengerCapacity < 1 || in.PassengerCapacity > 200 {
		return UpdateVehicleOutput{}, &domain.ValidationError{Field: "passenger_capacity", Rule: "range", Message: "passenger_capacity must be between 1 and 200"}
	}
	if in.ManufactureYear != nil && (*in.ManufactureYear < 1990 || *in.ManufactureYear > 2100) {
		return UpdateVehicleOutput{}, &domain.ValidationError{Field: "manufacture_year", Rule: "range", Message: "manufacture_year must be between 1990 and 2100"}
	}
	if cat := trimPtr(in.VehicleCategory); cat != nil && !domain.ValidVehicleCategory(*cat) {
		return UpdateVehicleOutput{}, &domain.ValidationError{Field: "vehicle_category", Rule: "invalid", Message: "invalid vehicle_category"}
	}

	var warnings []string
	if carrierStatus != "active" {
		warnings = append(warnings, "carrier_inactive")
	}
	if in.PassengerCapacity < cur.PassengerCapacity {
		n, err := uc.repo.CountActivePlannedRoutes(ctx, in.TenantID, in.ID)
		if err != nil {
			return UpdateVehicleOutput{}, err
		}
		if n > 0 {
			warnings = append(warnings, "capacity_below_planned_routes")
		}
	}

	cur.CarrierID = in.CarrierID
	cur.LicensePlate = norm
	cur.InternalCode = trimPtr(in.InternalCode)
	cur.Brand = trimPtr(in.Brand)
	cur.Model = trimPtr(in.Model)
	cur.ManufactureYear = in.ManufactureYear
	cur.PassengerCapacity = in.PassengerCapacity
	cur.VehicleCategory = trimPtr(in.VehicleCategory)
	cur.Notes = trimPtr(in.Notes)

	if err := uc.repo.Update(ctx, cur); err != nil {
		return UpdateVehicleOutput{}, err
	}
	return UpdateVehicleOutput{Vehicle: cur, Warnings: warnings}, nil
}
