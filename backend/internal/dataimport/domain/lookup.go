package domain

import (
	"context"

	"github.com/google/uuid"
)

type CarrierLookup struct {
	ID uuid.UUID
}

type VehicleLookup struct {
	ID                uuid.UUID
	CarrierID         uuid.UUID
	LicensePlate      string
	PassengerCapacity int
}

type DriverLookup struct {
	ID       uuid.UUID
	Document *string
}

type PassengerLookup struct {
	ID       uuid.UUID
	RouteID  *uuid.UUID
	Document *string
}

type RouteLookup struct {
	ID       uuid.UUID
	Code     string
}

// LookupReader provides cross-context lookup queries for imports.
type LookupReader interface {
	FindCarrierByDocumentDigits(ctx context.Context, tenantID uuid.UUID, documentDigits string) (*CarrierLookup, error)
	FindVehicleByPlateDigits(ctx context.Context, tenantID uuid.UUID, plateDigits string) (*VehicleLookup, error)
	FindDriverByDocumentDigits(ctx context.Context, tenantID uuid.UUID, documentDigits string) (*DriverLookup, error)
	FindPassengerByDocumentDigits(ctx context.Context, tenantID uuid.UUID, documentDigits string) (*PassengerLookup, error)
	FindRouteByCode(ctx context.Context, tenantID uuid.UUID, routeCode string) (*RouteLookup, error)
}
