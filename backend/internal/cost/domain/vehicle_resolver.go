package domain

import (
	"context"

	"github.com/google/uuid"
)

// DriverFuelVehicleResolver resolves the vehicle for POST /drivers/me/fuel-logs (RN-12.7).
// Implementation: active journey → in_progress execution vehicle; else latest execution on journey; else error.
type DriverFuelVehicleResolver interface {
	ResolveVehicleForDriverFuelLog(ctx context.Context, tenantID, driverID uuid.UUID) (uuid.UUID, error)
}
