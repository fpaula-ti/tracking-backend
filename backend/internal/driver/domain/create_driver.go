package domain

import (
	"github.com/google/uuid"
)

// CreateDriverAuthInput bundles identity + profile data for atomic driver onboarding.
type CreateDriverAuthInput struct {
	TenantID     uuid.UUID
	TenantCode   string // tenants.document (CNPJ), up to 20 chars for driver_credentials.tenant_code
	Name         string
	Document     string
	Email        string
	Phone        string
	PersonalCode string
	PasswordHash string
	DriverRoleID uuid.UUID
}

// CreateDriverAuthOutput returns identifiers after a successful transactional create.
type CreateDriverAuthOutput struct {
	DriverID uuid.UUID
	UserID   uuid.UUID
}
