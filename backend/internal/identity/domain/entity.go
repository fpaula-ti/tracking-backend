package domain

import (
	"time"

	"github.com/google/uuid"
)

// ─────────────────────────────────────────────
// JWT Claims
// ─────────────────────────────────────────────

// JWTClaims is the normalized claim set extracted from any JWT (Cognito or backend).
// TenantID is nil for platform-scoped tokens (scope == "platform").
type JWTClaims struct {
	UserID   uuid.UUID
	TenantID *uuid.UUID // nil for platform_* roles
	Role     string
	Scope    string // "tenant" | "platform"
	// Permissions is the effective atomic permission set for this token's primary role.
	// Used by the web SPA for UX gating; backend remains authoritative (RBAC middleware).
	Permissions []string
}

// IsTenantScoped returns true when the token belongs to a tenant user.
func (c *JWTClaims) IsTenantScoped() bool { return c.Scope == "tenant" }

// ─────────────────────────────────────────────
// User
// ─────────────────────────────────────────────

type UserStatus string

const (
	UserStatusActive   UserStatus = "active"
	UserStatusInactive UserStatus = "inactive"
)

type User struct {
	ID          uuid.UUID
	TenantID    *uuid.UUID
	Name        string
	Email       *string
	Phone       *string
	Sector      *string // setor na empresa (colaboradores de escritório; texto livre)
	CognitoSub  *string
	Status      UserStatus
	LastLoginAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// OfficeUserWithRoles is a tenant office user with office role names (excludes driver/passenger in listing).
type OfficeUserWithRoles struct {
	User
	RoleNames []string
}

// RoleCatalogEntry is one row from `roles` for UI dropdowns (source: BD only).
type RoleCatalogEntry struct {
	Name        string
	Scope       string
	Description string
}

// ─────────────────────────────────────────────
// Driver credentials
// ─────────────────────────────────────────────

const (
	DriverLockThresholdTemp      = 5
	DriverLockThresholdPermanent = 10
	DriverTempLockDuration       = 15 * time.Minute
	BcryptCost                   = 12
	PersonalCodeLength           = 6
	ActivationCodeLength         = 6
)

type DriverCredentials struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	TenantID       uuid.UUID
	TenantCode     string
	PersonalCode   string
	PasswordHash   string
	TempPassword   bool
	FailedAttempts int
	LockedUntil    *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// IsLocked returns true if the account is locked at the given time.
func (dc *DriverCredentials) IsLocked(now time.Time) bool {
	if dc.LockedUntil == nil {
		return false
	}
	// permanent lock: locked_until stored as zero time; temporary lock: future time
	return dc.LockedUntil.IsZero() || now.Before(*dc.LockedUntil)
}

// IsPermanentlyLocked returns true when the lock requires admin reset.
func (dc *DriverCredentials) IsPermanentlyLocked() bool {
	return dc.LockedUntil != nil && dc.LockedUntil.IsZero()
}

// ─────────────────────────────────────────────
// Office user credentials (tenant_admin, route_manager, finance, operations,
// viewer, platform_*). Authenticate via email + password issued by the
// backend when AWS Cognito is not configured for the deployment.
// ─────────────────────────────────────────────

const (
	OfficeLockThresholdTemp      = 5
	OfficeLockThresholdPermanent = 10
	OfficeTempLockDuration       = 15 * time.Minute
)

// OfficeRoleRef is one role assignment used to derive the primary JWT role for
// office login (users may have multiple non-driver/passenger roles).
type OfficeRoleRef struct {
	Name  string
	Scope string
}

type OfficeUserCredentials struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	TenantID       *uuid.UUID // nil for platform_* roles
	Role           string
	Scope          string // "tenant" | "platform"
	UserStatus     UserStatus
	PasswordHash   string
	TempPassword   bool
	FailedAttempts int
	LockedUntil    *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// IsLocked returns true if the account is locked at the given time.
func (oc *OfficeUserCredentials) IsLocked(now time.Time) bool {
	if oc.LockedUntil == nil {
		return false
	}
	return oc.LockedUntil.IsZero() || now.Before(*oc.LockedUntil)
}

// IsPermanentlyLocked returns true when the lock requires admin reset.
func (oc *OfficeUserCredentials) IsPermanentlyLocked() bool {
	return oc.LockedUntil != nil && oc.LockedUntil.IsZero()
}

// ─────────────────────────────────────────────
// Passenger activation
// ─────────────────────────────────────────────

type PassengerActivation struct {
	ID                 uuid.UUID
	UserID             uuid.UUID
	TenantID           uuid.UUID
	ActivationCodeHash *string
	ActivatedAt        *time.Time
	CreatedAt          time.Time
}

// IsActivated returns true when the passenger has completed activation.
func (pa *PassengerActivation) IsActivated() bool {
	return pa.ActivatedAt != nil
}

// ─────────────────────────────────────────────
// Refresh token
// ─────────────────────────────────────────────

type RefreshToken struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	TokenHash string
	Role      string
	ExpiresAt time.Time
	CreatedAt time.Time
	RevokedAt *time.Time
}

// IsValid returns true when the token is neither revoked nor expired.
func (rt *RefreshToken) IsValid(now time.Time) bool {
	return rt.RevokedAt == nil && now.Before(rt.ExpiresAt)
}

// ─────────────────────────────────────────────
// Device tokens
// ─────────────────────────────────────────────

type DevicePlatform string

const (
	PlatformAndroid DevicePlatform = "android"
	PlatformIOS     DevicePlatform = "ios"
)

type DeviceToken struct {
	UserID     uuid.UUID
	TenantID   uuid.UUID
	FCMToken   string
	Platform   DevicePlatform
	AppVersion string
}
