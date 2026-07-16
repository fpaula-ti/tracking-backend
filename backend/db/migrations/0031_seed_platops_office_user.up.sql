-- Office user for E2E / smoke (M20): platform_operations with audit.read only (no audit.export).
-- Mirrors scripts/dev-seed.sql platops block so `migrate up` alone is enough without re-running dev-seed.
-- Password hash: DevPass123! (bcrypt cost 12, same as other dev office users).

INSERT INTO users (id, tenant_id, name, email, status)
VALUES (
    '55555555-5555-5555-5555-555555555501',
    NULL,
    'Platform Ops',
    'platops@tracking.local',
    'active'
)
ON CONFLICT (id) DO UPDATE SET
    email      = EXCLUDED.email,
    name       = EXCLUDED.name,
    status     = EXCLUDED.status,
    tenant_id  = EXCLUDED.tenant_id,
    updated_at = now();

DELETE FROM user_roles WHERE user_id = '55555555-5555-5555-5555-555555555501';

INSERT INTO user_roles (user_id, role_id, tenant_id)
SELECT
    '55555555-5555-5555-5555-555555555501',
    r.id,
    NULL
FROM roles r
WHERE r.name = 'platform_operations';

INSERT INTO office_user_credentials (user_id, password_hash, temp_password)
VALUES (
    '55555555-5555-5555-5555-555555555501',
    '$2a$12$KsMWRYcgUfte0wy.WHTjaO0UAXI/i7eitGsYNfyPtDYnBsoqsg302',
    false
)
ON CONFLICT ON CONSTRAINT uq_office_user_credentials_user DO UPDATE SET
    password_hash = EXCLUDED.password_hash,
    temp_password = EXCLUDED.temp_password,
    updated_at    = now();
