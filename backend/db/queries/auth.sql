-- ─────────────────────────────────────────────
-- Users
-- ─────────────────────────────────────────────

-- name: CreateUser :one
INSERT INTO users (id, tenant_id, name, email, phone, sector, cognito_sub, status)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, tenant_id, name, email, phone, sector, cognito_sub, status, last_login_at, created_at, updated_at;

-- name: GetUserByID :one
SELECT id, tenant_id, name, email, phone, sector, cognito_sub, status, last_login_at, created_at, updated_at
FROM users
WHERE id = $1;

-- name: GetUserByEmail :one
SELECT id, tenant_id, name, email, phone, sector, cognito_sub, status, last_login_at, created_at, updated_at
FROM users
WHERE email = $1;

-- name: GetUserByCognitoSub :one
SELECT id, tenant_id, name, email, phone, sector, cognito_sub, status, last_login_at, created_at, updated_at
FROM users
WHERE cognito_sub = $1;

-- name: UpdateUserStatus :exec
UPDATE users SET status = $2, updated_at = now()
WHERE id = $1;

-- name: UpdateUserLastLogin :exec
UPDATE users SET last_login_at = now(), updated_at = now()
WHERE id = $1;

-- name: AssignUserRole :exec
INSERT INTO user_roles (user_id, role_id, tenant_id)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, role_id, tenant_id) DO NOTHING;

-- name: GetRolePermissions :many
SELECT p.code
FROM role_permissions rp
JOIN permissions p ON p.id = rp.permission_id
JOIN roles r ON r.id = rp.role_id
WHERE r.name = $1;

-- name: GetRoleByName :one
SELECT id, name, scope, description
FROM roles
WHERE name = $1;

-- ─────────────────────────────────────────────
-- Driver credentials
-- ─────────────────────────────────────────────

-- name: CreateDriverCredentials :one
INSERT INTO driver_credentials (id, user_id, tenant_id, tenant_code, personal_code, password_hash, temp_password)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, user_id, tenant_id, tenant_code, personal_code, password_hash, temp_password, failed_attempts, locked_until, created_at, updated_at;

-- name: GetDriverCredentialsByLogin :one
SELECT dc.id, dc.user_id, dc.tenant_id, dc.tenant_code, dc.personal_code, dc.password_hash,
       dc.temp_password, dc.failed_attempts, dc.locked_until, dc.created_at, dc.updated_at
FROM driver_credentials dc
WHERE dc.tenant_code = $1 AND dc.personal_code = $2;

-- name: GetDriverCredentialsByUserID :one
SELECT id, user_id, tenant_id, tenant_code, personal_code, password_hash,
       temp_password, failed_attempts, locked_until, created_at, updated_at
FROM driver_credentials
WHERE user_id = $1;

-- name: IncrementFailedAttempts :one
UPDATE driver_credentials
SET failed_attempts = failed_attempts + 1, updated_at = now()
WHERE id = $1
RETURNING failed_attempts;

-- name: SetDriverLocked :exec
UPDATE driver_credentials
SET locked_until = $2, updated_at = now()
WHERE id = $1;

-- name: ResetFailedAttempts :exec
UPDATE driver_credentials
SET failed_attempts = 0, locked_until = NULL, updated_at = now()
WHERE id = $1;

-- name: UpdateDriverPassword :exec
UPDATE driver_credentials
SET password_hash = $2, temp_password = $3, updated_at = now()
WHERE id = $1;

-- ─────────────────────────────────────────────
-- Office user credentials (email + password for tenant_admin, route_manager,
-- finance, operations, viewer, platform_*).
-- ─────────────────────────────────────────────

-- name: CreateOfficeUserCredentials :one
INSERT INTO office_user_credentials (id, user_id, password_hash, temp_password)
VALUES ($1, $2, $3, $4)
RETURNING id, user_id, password_hash, temp_password, failed_attempts, locked_until, created_at, updated_at;

-- name: GetOfficeUserCredentialsByEmail :one
SELECT ouc.id, ouc.user_id, u.tenant_id, u.status,
       ouc.password_hash, ouc.temp_password, ouc.failed_attempts, ouc.locked_until,
       ouc.created_at, ouc.updated_at
FROM office_user_credentials ouc
JOIN users u ON u.id = ouc.user_id
WHERE lower(trim(both from u.email)) = lower(trim(both from $1::text));

-- name: GetOfficeUserCredentialsByUserID :one
SELECT ouc.id, ouc.user_id, u.tenant_id, u.status,
       ouc.password_hash, ouc.temp_password, ouc.failed_attempts, ouc.locked_until,
       ouc.created_at, ouc.updated_at
FROM office_user_credentials ouc
JOIN users u ON u.id = ouc.user_id
WHERE ouc.user_id = $1;

-- name: ListOfficeRolesByUserID :many
SELECT r.name, r.scope
FROM user_roles ur
JOIN roles r ON r.id = ur.role_id
WHERE ur.user_id = $1
  AND r.name <> 'driver'
  AND r.name <> 'passenger';

-- name: IncrementOfficeFailedAttempts :one
UPDATE office_user_credentials
SET failed_attempts = failed_attempts + 1, updated_at = now()
WHERE id = $1
RETURNING failed_attempts;

-- name: SetOfficeLocked :exec
UPDATE office_user_credentials
SET locked_until = $2, updated_at = now()
WHERE id = $1;

-- name: ResetOfficeFailedAttempts :exec
UPDATE office_user_credentials
SET failed_attempts = 0, locked_until = NULL, updated_at = now()
WHERE id = $1;

-- name: UpdateOfficePassword :exec
UPDATE office_user_credentials
SET password_hash = $2, temp_password = $3, updated_at = now()
WHERE id = $1;

-- ─────────────────────────────────────────────
-- Passenger activations
-- ─────────────────────────────────────────────

-- name: CreatePassengerActivation :one
INSERT INTO passenger_activations (id, user_id, tenant_id, activation_code_hash)
VALUES ($1, $2, $3, $4)
RETURNING id, user_id, tenant_id, activation_code_hash, activated_at, created_at;

-- name: GetPassengerActivationByUserID :one
SELECT id, user_id, tenant_id, activation_code_hash, activated_at, created_at
FROM passenger_activations
WHERE user_id = $1;

-- name: ActivatePassenger :exec
UPDATE passenger_activations
SET activation_code_hash = NULL, activated_at = now()
WHERE user_id = $1;

-- name: SetPassengerActivationCode :exec
UPDATE passenger_activations
SET activation_code_hash = $2
WHERE user_id = $1;

-- ─────────────────────────────────────────────
-- Refresh tokens
-- ─────────────────────────────────────────────

-- name: CreateRefreshToken :one
INSERT INTO refresh_tokens (id, user_id, token_hash, role, expires_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, user_id, token_hash, role, expires_at, created_at, revoked_at;

-- name: GetRefreshTokenByHash :one
SELECT id, user_id, token_hash, role, expires_at, created_at, revoked_at
FROM refresh_tokens
WHERE token_hash = $1;

-- name: RevokeAllRefreshTokensForUser :exec
UPDATE refresh_tokens
SET revoked_at = now()
WHERE user_id = $1 AND revoked_at IS NULL;

-- name: RevokeRefreshToken :exec
UPDATE refresh_tokens
SET revoked_at = now()
WHERE id = $1;

-- ─────────────────────────────────────────────
-- Device tokens
-- ─────────────────────────────────────────────

-- name: UpsertDriverDeviceToken :exec
INSERT INTO driver_device_tokens (id, user_id, tenant_id, fcm_token, platform, app_version)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (user_id, fcm_token) DO UPDATE
SET platform = EXCLUDED.platform, app_version = EXCLUDED.app_version, updated_at = now();

-- name: UpsertPassengerDeviceToken :exec
INSERT INTO passenger_device_tokens (id, user_id, tenant_id, fcm_token, platform, app_version)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (user_id) DO UPDATE
SET fcm_token = EXCLUDED.fcm_token, platform = EXCLUDED.platform,
    app_version = EXCLUDED.app_version, updated_at = now();
