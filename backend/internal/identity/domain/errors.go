package domain

import "errors"

var (
	ErrInvalidCredentials        = errors.New("invalid credentials")
	ErrInvalidActivationCode     = errors.New("invalid activation code")
	ErrAccountLocked             = errors.New("account locked")
	ErrTenantSuspended           = errors.New("tenant suspended")
	ErrTempPasswordRequired      = errors.New("temporary password must be changed")
	ErrTokenInvalid              = errors.New("token invalid or expired")
	ErrTokenRevoked              = errors.New("token has been revoked")
	ErrActivationCodeUsed        = errors.New("activation code already used")
	ErrAlreadyActivated          = errors.New("passenger already activated")
	ErrUserNotFound              = errors.New("user not found")
	ErrWeakPassword              = errors.New("password does not meet requirements")
	ErrOldPasswordWrong          = errors.New("old password is incorrect")
	ErrForbiddenRole             = errors.New("insufficient role to perform this action")
	ErrDriverCredentialsNotFound = errors.New("driver credentials not found")
	ErrOfficeCredentialsNotFound = errors.New("office credentials not found")
	ErrUserInactive              = errors.New("user is inactive")
	ErrLastTenantAdmin           = errors.New("cannot remove or deactivate the last tenant admin")
	ErrCrossTenantUser           = errors.New("user does not belong to tenant")
	ErrRoleAssignmentNotFound    = errors.New("role assignment not found")
	ErrInvalidRoleCatalogScope   = errors.New("invalid role catalog scope")
)

// ConflictUserError is returned when a user with the same email/cognito_sub already exists.
type ConflictUserError struct {
	Field string
}

func (e *ConflictUserError) Error() string { return "user already exists: " + e.Field }

// ForbiddenRoleAssignmentError is returned when RN-02.4 blocks creating tenant_admin (caller not platform_admin).
type ForbiddenRoleAssignmentError struct {
	Message string
}

func (e *ForbiddenRoleAssignmentError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return "forbidden role assignment"
}

// InvalidTargetRoleError is returned when role_name is not allowed for the caller context.
type InvalidTargetRoleError struct {
	RoleName string
}

func (e *InvalidTargetRoleError) Error() string {
	return "invalid target role: " + e.RoleName
}
