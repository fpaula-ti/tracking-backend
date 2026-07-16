package domain

import (
	"time"

	"github.com/google/uuid"
)

// PassengerStatus is persisted in passengers.status.
type PassengerStatus string

const (
	PassengerStatusActive   PassengerStatus = "active"
	PassengerStatusInactive PassengerStatus = "inactive"
)

func (s PassengerStatus) Valid() bool {
	switch s {
	case PassengerStatusActive, PassengerStatusInactive:
		return true
	default:
		return false
	}
}

// GeocodeQuality matches passengers.geocode_quality CHECK.
type GeocodeQuality string

const (
	GeocodeNone    GeocodeQuality = "none"
	GeocodePartial GeocodeQuality = "partial"
	GeocodeOK      GeocodeQuality = "ok"
)

func (g GeocodeQuality) Valid() bool {
	switch g {
	case GeocodeNone, GeocodePartial, GeocodeOK:
		return true
	default:
		return false
	}
}

// Passenger is the tenant-scoped aggregate (module 07).
type Passenger struct {
	ID                      uuid.UUID
	TenantID                uuid.UUID
	UserID                  uuid.UUID
	ClientID                uuid.UUID
	PickupPointID           *uuid.UUID // optional boarding stop on route
	RouteID                 *uuid.UUID // direct route allocation; NULL = sem rota
	RouteName               *string    // populated on list reads (join routes)
	RouteCode               *string    // populated on list reads (join routes)
	Name                    string
	Document                *string
	ResidentialStreet       string
	ResidentialNumber       *string
	ResidentialNeighborhood *string
	ResidentialCity         string
	ResidentialState        string
	ResidentialZip          *string
	ResidentialLat          *float64
	ResidentialLng          *float64
	GeocodeQuality          GeocodeQuality
	PhotoURL                *string
	Status                  PassengerStatus
	Notes                   *string
	CreatedAt               time.Time
	UpdatedAt               time.Time
}

// PassengerFilter drives listing.
type PassengerFilter struct {
	TenantID uuid.UUID
	ClientID *uuid.UUID
	RouteID  *uuid.UUID
	Status   *PassengerStatus
	// HasRoute: nil = all; true = route_id IS NOT NULL; false = sem rota (route_id IS NULL).
	HasRoute *bool
	// HasPickupPoint: nil = all; true = pickup_point_id IS NOT NULL; false = sem parada.
	HasPickupPoint *bool
	Search   string
	Page     int
	Limit    int
}

// ValidateActivePassengerInvariants enforces RN-07 route vs pickup coherence.
func (p *Passenger) ValidateActivePassengerInvariants() error {
	if p.Status != PassengerStatusActive {
		return nil
	}
	if p.PickupPointID != nil && p.RouteID == nil {
		return &ValidationError{Field: "route_id", Rule: "required", Message: "route_id required when pickup_point_id is set"}
	}
	return nil
}
