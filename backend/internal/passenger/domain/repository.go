package domain

import (
	"context"

	"github.com/google/uuid"
)

// PassengerRepository persists passengers.
type PassengerRepository interface {
	Create(ctx context.Context, p *Passenger) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Passenger, error)
	GetByUserID(ctx context.Context, tenantID, userID uuid.UUID) (*Passenger, error)
	List(ctx context.Context, filter PassengerFilter) ([]Passenger, int, error)
	Update(ctx context.Context, p *Passenger) error
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status PassengerStatus) error
	UpdatePickupPoint(ctx context.Context, tenantID, passengerID, pickupPointID uuid.UUID) error
	UpdateRouteAndPickup(ctx context.Context, tenantID, passengerID uuid.UUID, routeID *uuid.UUID, pickupPointID *uuid.UUID) error
	ClearPickupPoint(ctx context.Context, tenantID, passengerID uuid.UUID) error
	CountActiveAtPickupPoint(ctx context.Context, tenantID, pickupPointID uuid.UUID) (int, error)
	CountActiveOnRoute(ctx context.Context, tenantID, routeID uuid.UUID) (int, error)
	CountPassengersLinkedToPickupPoint(ctx context.Context, tenantID, pickupPointID uuid.UUID) (int, error)
	// ExistsActivePassengerWithDocumentDigits returns true when an active passenger shares the same digit-only document key (import duplicate check).
	ExistsActivePassengerWithDocumentDigits(ctx context.Context, tenantID uuid.UUID, digits string) (bool, error)
}

// PickupPointRepository persists pickup points.
type PickupPointRepository interface {
	Create(ctx context.Context, pp *PickupPoint) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*PickupPoint, error)
	ListByRoute(ctx context.Context, tenantID, routeID uuid.UUID) ([]PickupPoint, error)
	Update(ctx context.Context, pp *PickupPoint) error
	BulkUpdateSequenceOrder(ctx context.Context, updates []SequenceOrderUpdate) error
	MaxSequenceOrder(ctx context.Context, tenantID, routeID uuid.UUID) (int, error)
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
}

// RouteReader reads route fields for validation (module 08).
type RouteReader interface {
	GetRouteForPassengerValidation(ctx context.Context, tenantID, routeID uuid.UUID) (clientID, vehicleID uuid.UUID, err error)
	GetRoutePickupAnchorContext(ctx context.Context, tenantID, routeID uuid.UUID) (*RoutePickupAnchorContext, error)
}

// TenantConfigReader reads tenant_configs (module 01).
type TenantConfigReader interface {
	GetMinStopDistanceM(ctx context.Context, tenantID uuid.UUID) (int, error)
	GetPickupPointSnapMaxM(ctx context.Context, tenantID uuid.UUID) (int, error)
}

// VehicleReader reads vehicle passenger_capacity (module 05).
type VehicleReader interface {
	GetPassengerCapacity(ctx context.Context, tenantID, vehicleID uuid.UUID) (int, error)
}

// ActivationPendingReader reads whether passenger_activations has pending code (module 02).
type ActivationPendingReader interface {
	HasPendingActivation(ctx context.Context, userID uuid.UUID) (bool, error)
}

// CreatePassengerTxInput is the atomic input for PassengerTxRepository.CreatePassenger (RN-07.8).
// Email and ActivationCodeHash are produced by the use case; all free-text fields are already trimmed.
type CreatePassengerTxInput struct {
	TenantID                uuid.UUID
	Name                    string
	Email                   string
	ClientID                uuid.UUID
	RouteID                 *uuid.UUID
	PickupPointID           *uuid.UUID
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
	Notes                   *string
	ActivationCodeHash      string
}

// CreatePassengerTxResult carries IDs produced by an atomic passenger creation.
type CreatePassengerTxResult struct {
	UserID      uuid.UUID
	PassengerID uuid.UUID
}

// PassengerTxRepository groups multi-table transactional operations that cannot
// be expressed through PassengerRepository alone (user + activation + passenger).
// Use cases depend on this port so the application layer stays free of
// infrastructure imports and pgx types (RN-07 clean architecture).
type PassengerTxRepository interface {
	// CreatePassenger performs user + user_roles + passenger_activations + passengers inserts atomically.
	CreatePassenger(ctx context.Context, in CreatePassengerTxInput) (*CreatePassengerTxResult, error)
	// DeactivatePassengerCascade flips passenger to inactive, revokes refresh tokens, and collapses
	// the pickup point + sequence when no active passengers remain (RN-07.3).
	DeactivatePassengerCascade(ctx context.Context, tenantID, passengerID uuid.UUID) error
	// RegenerateActivationCode replaces the bcrypt activation hash and revokes refresh tokens.
	RegenerateActivationCode(ctx context.Context, tenantID, userID uuid.UUID, codeHash string) error
}
