package handler

// Stable error.code values for identity/auth HTTP responses (see contracts/error-codes.md).
const (
	CodeAccountLocked         = "ACCOUNT_LOCKED"
	CodeTenantSuspended       = "TENANT_SUSPENDED"
	CodeInvalidCredentials    = "INVALID_CREDENTIALS"
	CodeInvalidToken          = "INVALID_TOKEN"
	CodeRefreshTokenRevoked   = "REFRESH_TOKEN_REVOKED"
	CodeInvalidActivationCode = "INVALID_ACTIVATION_CODE"
	CodeActivationCodeUsed    = "ACTIVATION_CODE_USED"
	CodeAlreadyActivated      = "ALREADY_ACTIVATED"
	CodeUserInactive          = "USER_INACTIVE"
)
