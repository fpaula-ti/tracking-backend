package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// DriverCredentialsRepository handles driver login credential persistence.
type DriverCredentialsRepository interface {
	Create(ctx context.Context, dc *DriverCredentials) error
	GetByLogin(ctx context.Context, tenantCode, personalCode string) (*DriverCredentials, error)
	GetByUserID(ctx context.Context, userID uuid.UUID) (*DriverCredentials, error)
	IncrementFailedAttempts(ctx context.Context, id uuid.UUID) (int, error)
	SetLocked(ctx context.Context, id uuid.UUID, until *time.Time) error
	ResetFailedAttempts(ctx context.Context, id uuid.UUID) error
	UpdatePassword(ctx context.Context, id uuid.UUID, hash string, tempPassword bool) error
	// PersonalCodeTaken returns true if (tenant_code, personal_code) already exists (RN-06.5 uniqueness).
	PersonalCodeTaken(ctx context.Context, tenantCode, personalCode string) (bool, error)
	// UpdatePersonalCode replaces the personal code after regenerate (still plain in DB for lookup).
	UpdatePersonalCode(ctx context.Context, userID uuid.UUID, personalCode string) error
}

// OfficeUserCredentialsRepository handles email/password credentials for
// office users (tenant_admin, route_manager, finance, operations, viewer,
// platform_*). Coexists with Cognito via dual-issuer JWT middleware.
type OfficeUserCredentialsRepository interface {
	Create(ctx context.Context, oc *OfficeUserCredentials) error
	GetByEmail(ctx context.Context, email string) (*OfficeUserCredentials, error)
	GetByUserID(ctx context.Context, userID uuid.UUID) (*OfficeUserCredentials, error)
	// ListOfficeRolesByUserID returns assigned roles excluding driver/passenger (same filter as office login).
	ListOfficeRolesByUserID(ctx context.Context, userID uuid.UUID) ([]OfficeRoleRef, error)
	IncrementFailedAttempts(ctx context.Context, id uuid.UUID) (int, error)
	SetLocked(ctx context.Context, id uuid.UUID, until *time.Time) error
	ResetFailedAttempts(ctx context.Context, id uuid.UUID) error
	UpdatePassword(ctx context.Context, id uuid.UUID, hash string, tempPassword bool) error
}

// PassengerActivationRepository handles passenger activation state.
type PassengerActivationRepository interface {
	Create(ctx context.Context, pa *PassengerActivation) error
	GetByUserID(ctx context.Context, userID uuid.UUID) (*PassengerActivation, error)
	// FindByActivationCode resolves a pending activation by comparing bcrypt hashes (RN-02.10).
	FindByActivationCode(ctx context.Context, rawCode string) (*PassengerActivation, error)
	Activate(ctx context.Context, userID uuid.UUID) error
	SetActivationCode(ctx context.Context, userID uuid.UUID, codeHash string) error
}

// RefreshTokenRepository manages refresh token lifecycle.
type RefreshTokenRepository interface {
	Create(ctx context.Context, t *RefreshToken) error
	GetByHash(ctx context.Context, hash string) (*RefreshToken, error)
	// RevokeAllForUser implements RN-02.7: one active session per user.
	RevokeAllForUser(ctx context.Context, userID uuid.UUID) error
	Revoke(ctx context.Context, id uuid.UUID) error
}

// UserRepository manages the unified users table.
type UserRepository interface {
	Create(ctx context.Context, u *User) error
	GetByID(ctx context.Context, id uuid.UUID) (*User, error)
	GetByEmail(ctx context.Context, email string) (*User, error)
	GetByCognitoSub(ctx context.Context, sub string) (*User, error)
	// CountUsersWithEmailInTenant returns how many users in the tenant share the same email (case-insensitive, trimmed).
	CountUsersWithEmailInTenant(ctx context.Context, tenantID uuid.UUID, email string) (int, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status UserStatus) error
	UpdateLastLogin(ctx context.Context, id uuid.UUID) error
	AssignRole(ctx context.Context, userID, roleID uuid.UUID, tenantID *uuid.UUID) error
	GetRoleByName(ctx context.Context, name string) (uuid.UUID, string, error) // id, scope
	// Office user admin (tenant-scoped)
	ListOfficeUsersWithRoles(ctx context.Context, tenantID uuid.UUID, roleFilter, statusFilter *string, limit, offset int) ([]OfficeUserWithRoles, int, error)
	GetOfficeUserWithRoles(ctx context.Context, tenantID, userID uuid.UUID) (*OfficeUserWithRoles, error)
	UpdateUserEmailPhone(ctx context.Context, tenantID, userID uuid.UUID, email, phone, sector *string) error
	CountOtherUsersWithEmailInTenant(ctx context.Context, tenantID, excludeUserID uuid.UUID, email string) (int, error)
	// ListOfficeRoleCatalog returns roles for UI dropdowns (BD only). scope must be "tenant" or "platform".
	ListOfficeRoleCatalog(ctx context.Context, scope string) ([]RoleCatalogEntry, error)
	RemoveUserRoleByRoleName(ctx context.Context, tenantID, userID uuid.UUID, roleName string) error
	ListOfficeRoleNamesForUser(ctx context.Context, tenantID, userID uuid.UUID) ([]string, error)
	CountActiveTenantAdmins(ctx context.Context, tenantID uuid.UUID) (int, error)
	UserHasRoleName(ctx context.Context, tenantID, userID uuid.UUID, roleName string) (bool, error)
}

// PermissionRepository loads role→permissions for RBAC.
type PermissionRepository interface {
	GetPermissionsForRole(ctx context.Context, roleName string) ([]string, error)
}

// DeviceTokenRepository manages FCM push tokens.
type DeviceTokenRepository interface {
	UpsertDriverToken(ctx context.Context, dt *DeviceToken) error
	UpsertPassengerToken(ctx context.Context, dt *DeviceToken) error
	// ListDriverFCMTokensByUser returns distinct non-empty FCM registration tokens for the user in tenant (driver app).
	ListDriverFCMTokensByUser(ctx context.Context, tenantID, userID uuid.UUID) ([]string, error)
	// ListPassengerFCMTokensByUser returns the FCM token for the passenger user in tenant (one active device).
	ListPassengerFCMTokensByUser(ctx context.Context, tenantID, userID uuid.UUID) ([]string, error)
}

// JWTIssuer signs and validates backend-issued JWT tokens.
type JWTIssuer interface {
	IssueAccessToken(claims JWTClaims) (string, error)
	// IssueRefreshToken returns the raw token (returned to client) and its SHA-256 hash.
	IssueRefreshToken(userID uuid.UUID, role string, ttl time.Duration) (raw, hash string, expiresAt time.Time, err error)
	ValidateToken(raw string) (*JWTClaims, error)
}

// TenantStatusReader reads the tenant status to block logins for suspended tenants.
// Defined here so the domain does not import the tenant bounded context.
type TenantStatusReader interface {
	GetTenantStatus(ctx context.Context, tenantID uuid.UUID) (string, error)
}
