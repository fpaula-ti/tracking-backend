package handler

import (
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

type createVehicleRequest struct {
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
	Status string  `json:"status"`
	Reason *string `json:"reason"`
	Notes  *string `json:"notes"`
}

type createFixedCostRequest struct {
	Category      string  `json:"category"`
	Description   *string `json:"description"`
	Amount        string  `json:"amount"`
	Periodicity   string  `json:"periodicity"`
	EffectiveFrom string  `json:"effective_from"`
}

type updateFixedCostRequest struct {
	Category      string  `json:"category"`
	Description   *string `json:"description"`
	Amount        string  `json:"amount"`
	Periodicity   string  `json:"periodicity"`
	EffectiveFrom string  `json:"effective_from"`
}

type vehicleListItemResponse struct {
	ID                uuid.UUID `json:"id"`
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

func toVehicleDetailResponse(v *domain.Vehicle, plannedRoutes int, hasActiveFixed bool) map[string]any {
	m := map[string]any{
		"id":                         v.ID,
		"tenant_id":                  v.TenantID,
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
		"has_active_fixed_costs":     hasActiveFixed,
	}
	return m
}

type statusHistoryEntryResponse struct {
	ID         uuid.UUID  `json:"id"`
	TenantID   uuid.UUID  `json:"tenant_id"`
	VehicleID  uuid.UUID  `json:"vehicle_id"`
	FromStatus *string    `json:"from_status"`
	ToStatus   string     `json:"to_status"`
	ChangedAt  time.Time  `json:"changed_at"`
	ChangedBy  *uuid.UUID `json:"changed_by"`
	Reason     *string    `json:"reason"`
	Notes      *string    `json:"notes"`
}

func toStatusHistoryEntry(h *domain.VehicleStatusChange) statusHistoryEntryResponse {
	var from *string
	if h.FromStatus != nil {
		s := string(*h.FromStatus)
		from = &s
	}
	return statusHistoryEntryResponse{
		ID:         h.ID,
		TenantID:   h.TenantID,
		VehicleID:  h.VehicleID,
		FromStatus: from,
		ToStatus:   string(h.ToStatus),
		ChangedAt:  h.ChangedAt,
		ChangedBy:  h.ChangedBy,
		Reason:     h.Reason,
		Notes:      h.Notes,
	}
}

type fixedCostResponse struct {
	ID             uuid.UUID  `json:"id"`
	TenantID       uuid.UUID  `json:"tenant_id"`
	VehicleID      uuid.UUID  `json:"vehicle_id"`
	Category       string     `json:"category"`
	Description    *string    `json:"description,omitempty"`
	Amount         string     `json:"amount"`
	Periodicity    string     `json:"periodicity"`
	EffectiveFrom  time.Time  `json:"effective_from"`
	EffectiveUntil *time.Time `json:"effective_until"`
	CreatedBy      uuid.UUID  `json:"created_by"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func toFixedCostResponse(fc *domain.VehicleFixedCost) fixedCostResponse {
	return fixedCostResponse{
		ID:             fc.ID,
		TenantID:       fc.TenantID,
		VehicleID:      fc.VehicleID,
		Category:       string(fc.Category),
		Description:    fc.Description,
		Amount:         fc.Amount,
		Periodicity:    string(fc.Periodicity),
		EffectiveFrom:  fc.EffectiveFrom,
		EffectiveUntil: fc.EffectiveUntil,
		CreatedBy:      fc.CreatedBy,
		CreatedAt:      fc.CreatedAt,
		UpdatedAt:      fc.UpdatedAt,
	}
}
