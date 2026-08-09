package handler

import (
	"encoding/json"
	"time"

	"github.com/FlavioVilaca/tracking/internal/carrier/domain"
)

func toCarrierResponse(c *domain.Carrier) map[string]any {
	if c == nil {
		return nil
	}
	return map[string]any{
		"id":                    c.ID.String(),
		"tenant_id":             c.TenantID.String(),
		"name":                  c.Name,
		"legal_name":            c.LegalName,
		"document":              c.Document,
		"contact_name":          c.ContactName,
		"phone":                 c.Phone,
		"email":                 c.Email,
		"contracted_vehicles":   c.ContractedVehicles,
		"seats_per_vehicle":     c.SeatsPerVehicle,
		"contract_routes_count": c.ContractRoutesCount,
		"contract_closed_value": c.ContractClosedValue,
		"currency":              c.Currency,
		"notes":                 c.Notes,
		"base_address":          c.BaseAddress,
		"base_lat":              c.BaseLat,
		"base_lng":              c.BaseLng,
		"status":                string(c.Status),
		"created_at":            c.CreatedAt.UTC().Format(time.RFC3339Nano),
		"updated_at":            c.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
}

type createCarrierRequest struct {
	Name                string      `json:"name"`
	LegalName           string      `json:"legal_name"`
	Document            string      `json:"document"`
	ContactName         string      `json:"contact_name"`
	Phone               string      `json:"phone"`
	Email               string      `json:"email"`
	ContractedVehicles  int         `json:"contracted_vehicles"`
	SeatsPerVehicle     int         `json:"seats_per_vehicle"`
	ContractRoutesCount int         `json:"contract_routes_count"`
	ContractClosedValue json.Number `json:"contract_closed_value"`
	Currency            string      `json:"currency"`
	Notes               *string     `json:"notes"`
	BaseAddress         string      `json:"base_address"`
	BaseLat             float64     `json:"base_lat"`
	BaseLng             float64     `json:"base_lng"`
}

type updateCarrierRequest struct {
	Name                string      `json:"name"`
	LegalName           string      `json:"legal_name"`
	Document            string      `json:"document"`
	ContactName         string      `json:"contact_name"`
	Phone               string      `json:"phone"`
	Email               string      `json:"email"`
	ContractedVehicles  int         `json:"contracted_vehicles"`
	SeatsPerVehicle     int         `json:"seats_per_vehicle"`
	ContractRoutesCount int         `json:"contract_routes_count"`
	ContractClosedValue json.Number `json:"contract_closed_value"`
	Currency            string      `json:"currency"`
	Notes               *string     `json:"notes"`
	BaseAddress         string      `json:"base_address"`
	BaseLat             float64     `json:"base_lat"`
	BaseLng             float64     `json:"base_lng"`
}

type patchCarrierStatusRequest struct {
	Status string `json:"status"`
}
