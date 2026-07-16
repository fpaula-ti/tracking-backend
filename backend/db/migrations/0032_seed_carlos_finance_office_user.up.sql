-- Persona Carlos (finance) — smoke E2E / dev. UUID distinto de platops (0031) e de renata/marcos.
-- Alinha a scripts/dev-seed.sql após correção do conflito 5555…501.

INSERT INTO users (id, tenant_id, name, email, status)
VALUES (
    '66666666-6666-6666-6666-666666666601',
    '00000000-0000-0000-0000-000000000001',
    'Carlos Finance',
    'carlos@tracking.local',
    'active'
)
ON CONFLICT (id) DO UPDATE SET
    email      = EXCLUDED.email,
    name       = EXCLUDED.name,
    status     = EXCLUDED.status,
    updated_at = now();

DELETE FROM user_roles WHERE user_id = '66666666-6666-6666-6666-666666666601';

INSERT INTO user_roles (user_id, role_id, tenant_id)
SELECT
    '66666666-6666-6666-6666-666666666601',
    r.id,
    '00000000-0000-0000-0000-000000000001'
FROM roles r
WHERE r.name = 'finance';

INSERT INTO office_user_credentials (user_id, password_hash, temp_password)
VALUES (
    '66666666-6666-6666-6666-666666666601',
    '$2a$12$KsMWRYcgUfte0wy.WHTjaO0UAXI/i7eitGsYNfyPtDYnBsoqsg302',
    false
)
ON CONFLICT ON CONSTRAINT uq_office_user_credentials_user DO UPDATE SET
    password_hash = EXCLUDED.password_hash,
    temp_password = EXCLUDED.temp_password,
    updated_at    = now();
