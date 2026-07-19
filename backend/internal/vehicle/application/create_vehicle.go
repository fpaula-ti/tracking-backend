package application

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

// CreateVehicleInput holds fields to create a vehicle.
type CreateVehicleInput struct {
	TenantID          uuid.UUID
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

// CreateVehicleOutput is returned after successful creation.
type CreateVehicleOutput struct {
	Vehicle  *domain.Vehicle
	Warnings []string
}

// CreateVehicleUseCase creates a vehicle as active.
type CreateVehicleUseCase struct {
	repo domain.Repository
}

// NewCreateVehicleUseCase constructs the use case.
func NewCreateVehicleUseCase(repo domain.Repository) *CreateVehicleUseCase {
	return &CreateVehicleUseCase{repo: repo}
}

// Execute validates and persists a new vehicle as active.
func (uc *CreateVehicleUseCase) Execute(ctx context.Context, in CreateVehicleInput) (CreateVehicleOutput, error) {
	if in.CarrierID == uuid.Nil {
		return CreateVehicleOutput{}, &domain.ValidationError{Field: "carrier_id", Rule: "required", Message: "carrier_id is required"}
	}
	carrierStatus, err := uc.repo.GetCarrierInTenant(ctx, in.TenantID, in.CarrierID)
	if err != nil {
		return CreateVehicleOutput{}, err
	}

	norm := domain.NormalizeLicensePlate(in.LicensePlate)
	if err := domain.ValidateLicensePlate(norm); err != nil {
		return CreateVehicleOutput{}, err
	}
	if in.PassengerCapacity < 1 || in.PassengerCapacity > 200 {
		return CreateVehicleOutput{}, &domain.ValidationError{Field: "passenger_capacity", Rule: "range", Message: "passenger_capacity must be between 1 and 200"}
	}
	if in.ManufactureYear != nil && (*in.ManufactureYear < 1990 || *in.ManufactureYear > 2100) {
		return CreateVehicleOutput{}, &domain.ValidationError{Field: "manufacture_year", Rule: "range", Message: "manufacture_year must be between 1990 and 2100"}
	}
	if cat := trimPtr(in.VehicleCategory); cat != nil && !domain.ValidVehicleCategory(*cat) {
		return CreateVehicleOutput{}, &domain.ValidationError{Field: "vehicle_category", Rule: "invalid", Message: "invalid vehicle_category"}
	}

	var warnings []string
	if carrierStatus != "active" {
		warnings = append(warnings, "carrier_inactive")
	}

	v := &domain.Vehicle{
		ID:                uuid.New(),
		TenantID:          in.TenantID,
		CarrierID:         in.CarrierID,
		LicensePlate:      norm,
		InternalCode:      trimPtr(in.InternalCode),
		Brand:             trimPtr(in.Brand),
		Model:             trimPtr(in.Model),
		ManufactureYear:   in.ManufactureYear,
		PassengerCapacity: in.PassengerCapacity,
		VehicleCategory:   trimPtr(in.VehicleCategory),
		Status:            domain.VehicleStatusActive,
		Notes:             trimPtr(in.Notes),
	}

	if err := uc.repo.Create(ctx, v); err != nil {
		return CreateVehicleOutput{}, err
	}
	return CreateVehicleOutput{Vehicle: v, Warnings: warnings}, nil
}

func trimPtr(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	return &t
}
