package domain

import (
	"context"

	"github.com/google/uuid"
)

// DriverRepository persists driver profiles.
type DriverRepository interface {
	// CreateDriverWithAuth inserts users, driver_credentials, user_roles, and drivers in one DB transaction.
	CreateDriverWithAuth(ctx context.Context, in CreateDriverAuthInput) (CreateDriverAuthOutput, error)
	// ResolveTenantDocumentCode returns tenants.document (CNPJ) for driver_credentials.tenant_code.
	ResolveTenantDocumentCode(ctx context.Context, tenantID uuid.UUID) (string, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Driver, error)
	GetByUserID(ctx context.Context, tenantID, userID uuid.UUID) (*Driver, error)
	List(ctx context.Context, filter DriverFilter) ([]Driver, int, error)
	Update(ctx context.Context, d *Driver) error
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status DriverStatus) error
	HasActivePlannedRoutes(ctx context.Context, tenantID, driverID uuid.UUID) (int, error)
	// SetInactiveRevokeTokens sets driver inactive and revokes refresh tokens in one transaction (RN-06.7).
	SetInactiveRevokeTokens(ctx context.Context, tenantID, driverID, userID uuid.UUID) error
}
