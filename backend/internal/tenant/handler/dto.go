package handler

import (
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/tenant/domain"
)

// ── Request DTOs ──────────────────────────────────────────────

type createTenantRequest struct {
	Name               string  `json:"name"`
	LegalName          string  `json:"legal_name"`
	Document           string  `json:"document"`
	Email              string  `json:"email"`
	Phone              string  `json:"phone"`
	Slug               string  `json:"slug"`
	DestinationAddress string  `json:"destination_address"`
	DestinationLat     float64 `json:"destination_lat"`
	DestinationLng     float64 `json:"destination_lng"`
	Notes              string  `json:"notes"`
	Timezone           string  `json:"timezone"`
	IbgeMunicipioID    int     `json:"ibge_municipio_id"`
}

type updateTenantRequest struct {
	Name               string  `json:"name"`
	LegalName          string  `json:"legal_name"`
	Email              string  `json:"email"`
	Phone              string  `json:"phone"`
	DestinationAddress string  `json:"destination_address"`
	DestinationLat     float64 `json:"destination_lat"`
	DestinationLng     float64 `json:"destination_lng"`
	Notes              string  `json:"notes"`
	Timezone           string  `json:"timezone"`
	IbgeMunicipioID    int     `json:"ibge_municipio_id"`
}

type updateStatusRequest struct {
	Status string `json:"status"`
}

type updateConfigRequest struct {
	MaxRouteDurationMin     int `json:"max_route_duration_min"`
	DefaultArrivalBufferMin int `json:"default_arrival_buffer_min"`
	MinStopDistanceM        int `json:"min_stop_distance_m"`
	GPSIntervalRouteS       int `json:"gps_interval_route_s"`
	GPSIntervalIdleS        int `json:"gps_interval_idle_s"`
}

// ── Response DTOs ─────────────────────────────────────────────

type tenantResponse struct {
	ID                  uuid.UUID `json:"id"`
	Name                string    `json:"name"`
	LegalName           string    `json:"legal_name"`
	Document            string    `json:"document"`
	Email               string    `json:"email"`
	Phone               string    `json:"phone"`
	Slug                string    `json:"slug"`
	DestinationAddress  string    `json:"destination_address"`
	DestinationLat      float64   `json:"destination_lat"`
	DestinationLng      float64   `json:"destination_lng"`
	Notes               string    `json:"notes"`
	Status              string    `json:"status"`
	Timezone            string    `json:"timezone"`
	IbgeMunicipioID     int       `json:"ibge_municipio_id"`
	IbgeMunicipioName   string    `json:"ibge_municipio_name"`
	IbgeUF              string    `json:"ibge_uf"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

type tenantConfigResponse struct {
	ID                      uuid.UUID `json:"id"`
	TenantID                uuid.UUID `json:"tenant_id"`
	MaxRouteDurationMin     int       `json:"max_route_duration_min"`
	DefaultArrivalBufferMin int       `json:"default_arrival_buffer_min"`
	MinStopDistanceM        int       `json:"min_stop_distance_m"`
	GPSIntervalRouteS       int       `json:"gps_interval_route_s"`
	GPSIntervalIdleS        int       `json:"gps_interval_idle_s"`
	UpdatedAt               time.Time `json:"updated_at"`
}

type createTenantResponse struct {
	Tenant tenantResponse       `json:"tenant"`
	Config tenantConfigResponse `json:"config"`
}

// ── Mappers ───────────────────────────────────────────────────

func toTenantResponse(t *domain.Tenant) tenantResponse {
	return tenantResponse{
		ID:                 t.ID,
		Name:               t.Name,
		LegalName:          t.LegalName,
		Document:           t.Document,
		Email:              t.Email,
		Phone:              t.Phone,
		Slug:               t.Slug,
		DestinationAddress: t.DestinationAddress,
		DestinationLat:     t.DestinationLat,
		DestinationLng:     t.DestinationLng,
		Notes:              t.Notes,
		Status:             string(t.Status),
		Timezone:           t.Timezone,
		IbgeMunicipioID:    t.IbgeMunicipioID,
		IbgeMunicipioName:  t.IbgeMunicipioName,
		IbgeUF:             t.IbgeUF,
		CreatedAt:          t.CreatedAt,
		UpdatedAt:          t.UpdatedAt,
	}
}

func toConfigResponse(c *domain.TenantConfig) tenantConfigResponse {
	return tenantConfigResponse{
		ID:                      c.ID,
		TenantID:                c.TenantID,
		MaxRouteDurationMin:     c.MaxRouteDurationMin,
		DefaultArrivalBufferMin: c.DefaultArrivalBufferMin,
		MinStopDistanceM:        c.MinStopDistanceM,
		GPSIntervalRouteS:       c.GPSIntervalRouteS,
		GPSIntervalIdleS:        c.GPSIntervalIdleS,
		UpdatedAt:               c.UpdatedAt,
	}
}
