package handler

import (
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

type createVehicleRequest struct {
	CarrierID         string  `json:"carrier_id"`
	LicensePlate      string  `json:"license_plate"`
	InternalCode      *string `json:"internal_code"`
	Brand             *string `json:"brand"`
	Model             *string `json:"model"`
	ManufactureYear   *int    `json:"manufacture_year"`
	PassengerCapacity int     `json:"passenger_capacity"`
	VehicleCategory   *string `json:"vehicle_category"`
	Notes             *string `json:"notes"`
}

type updateVehicleRequest struct {
	CarrierID         string  `json:"carrier_id"`
	LicensePlate      string  `json:"license_plate"`
	InternalCode      *string `json:"internal_code"`
	Brand             *string `json:"brand"`
	Model             *string `json:"model"`
	ManufactureYear   *int    `json:"manufacture_year"`
	PassengerCapacity int     `json:"passenger_capacity"`
	VehicleCategory   *string `json:"vehicle_category"`
	Notes             *string `json:"notes"`
}

type patchVehicleStatusRequest struct {
	Status string `json:"status"`
}

type vehicleListItemResponse struct {
	ID                uuid.UUID `json:"id"`
	CarrierID         uuid.UUID `json:"carrier_id"`
	LicensePlate      string    `json:"license_plate"`
	InternalCode      *string   `json:"internal_code,omitempty"`
	Brand             *string   `json:"brand,omitempty"`
	Model             *string   `json:"model,omitempty"`
	ManufactureYear   *int      `json:"manufacture_year,omitempty"`
	PassengerCapacity int       `json:"passenger_capacity"`
	Status            string    `json:"status"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

func toVehicleListItem(v *domain.Vehicle) vehicleListItemResponse {
	return vehicleListItemResponse{
		ID:                v.ID,
		CarrierID:         v.CarrierID,
		LicensePlate:      v.LicensePlate,
		InternalCode:      v.InternalCode,
		Brand:             v.Brand,
		Model:             v.Model,
		ManufactureYear:   v.ManufactureYear,
		PassengerCapacity: v.PassengerCapacity,
		Status:            string(v.Status),
		CreatedAt:         v.CreatedAt,
		UpdatedAt:         v.UpdatedAt,
	}
}

func toVehicleDetailResponse(v *domain.Vehicle, plannedRoutes int) map[string]any {
	return map[string]any{
		"id":                         v.ID,
		"tenant_id":                  v.TenantID,
		"carrier_id":                 v.CarrierID,
		"license_plate":              v.LicensePlate,
		"internal_code":              v.InternalCode,
		"brand":                      v.Brand,
		"model":                      v.Model,
		"manufacture_year":           v.ManufactureYear,
		"passenger_capacity":         v.PassengerCapacity,
		"vehicle_category":           v.VehicleCategory,
		"status":                     string(v.Status),
		"notes":                      v.Notes,
		"created_at":                 v.CreatedAt,
		"updated_at":                 v.UpdatedAt,
		"active_planned_route_count": plannedRoutes,
	}
}
