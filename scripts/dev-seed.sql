-- Dev seed — tenant + utilizadores office + dados mínimos para smoke.
-- Consumido por: make seed-dev
-- Pré-requisito: migrate-up com schema atual (tenants.destination_* em 0001_init).
-- Password de todos os office users: DevPass123!
-- bcrypt cost 12 (cmd/devprintpw): $2a$12$ba47TXxypAzQU7aZHypKr.BwJqj0jx6ad8uGLN7e3psZYmjFEAzI.

BEGIN;

-- Roles IDs (seeded in 0001_init.up.sql)
-- platform_admin:  2fa5d3b6-d36b-4d76-97bd-318dfabc9b3e
-- tenant_admin:    d46d125b-d39e-4d6a-a796-d08780be86d3
-- route_manager:   47b45781-7815-4a1a-9ed6-f69dd5a958b7
-- operations:      184f8918-e8dc-4661-bce4-02526497df4f
-- viewer / finance-like ops: use operations or viewer as needed

-- ── Tenant ──────────────────────────────────────────────
INSERT INTO tenants (
  id, name, legal_name, document, email, phone, slug,
  destination_address, destination_lat, destination_lng,
  status, timezone, ibge_municipio_id
) VALUES (
  '660e8400-e29b-41d4-a716-446655440001',
  'Dev Tenant',
  'Dev Tenant Industria LTDA',
  '11222333000181',
  'contato@dev-tenant.local',
  '+5511999990000',
  'dev-tenant',
  'Av. Paulista, 1000, São Paulo, SP',
  -23.5505200,
  -46.6333080,
  'active',
  'America/Sao_Paulo',
  3550308
)
ON CONFLICT (id) DO UPDATE SET
  destination_address = EXCLUDED.destination_address,
  destination_lat = EXCLUDED.destination_lat,
  destination_lng = EXCLUDED.destination_lng,
  status = 'active',
  updated_at = now();

-- ── Users ───────────────────────────────────────────────
-- platform@ (scope platform — tenant_id NULL)
INSERT INTO users (id, tenant_id, name, email, phone, status)
VALUES (
  '11111111-1111-1111-1111-111111111101',
  NULL,
  'Platform Admin',
  'platform@tracking.local',
  '+5511999990001',
  'active'
)
ON CONFLICT (id) DO UPDATE SET email = EXCLUDED.email, status = 'active', updated_at = now();

-- dev@ tenant_admin
INSERT INTO users (id, tenant_id, name, email, phone, status)
VALUES (
  '11111111-1111-1111-1111-111111111102',
  '660e8400-e29b-41d4-a716-446655440001',
  'Dev Admin',
  'dev@tracking.local',
  '+5511999990002',
  'active'
)
ON CONFLICT (id) DO UPDATE SET email = EXCLUDED.email, status = 'active', updated_at = now();

-- renata@ route_manager
INSERT INTO users (id, tenant_id, name, email, phone, status)
VALUES (
  '11111111-1111-1111-1111-111111111103',
  '660e8400-e29b-41d4-a716-446655440001',
  'Renata Rotas',
  'renata@tracking.local',
  '+5511999990003',
  'active'
)
ON CONFLICT (id) DO UPDATE SET email = EXCLUDED.email, status = 'active', updated_at = now();

-- carlos@ operations (smokes vehicles/users)
INSERT INTO users (id, tenant_id, name, email, phone, status)
VALUES (
  '11111111-1111-1111-1111-111111111104',
  '660e8400-e29b-41d4-a716-446655440001',
  'Carlos Operacoes',
  'carlos@tracking.local',
  '+5511999990004',
  'active'
)
ON CONFLICT (id) DO UPDATE SET email = EXCLUDED.email, status = 'active', updated_at = now();

-- marcos@ viewer / drivers smoke
INSERT INTO users (id, tenant_id, name, email, phone, status)
VALUES (
  '11111111-1111-1111-1111-111111111105',
  '660e8400-e29b-41d4-a716-446655440001',
  'Marcos Viewer',
  'marcos@tracking.local',
  '+5511999990005',
  'active'
)
ON CONFLICT (id) DO UPDATE SET email = EXCLUDED.email, status = 'active', updated_at = now();

-- Unique email index may exist on lower(email) — also upsert by email if id differs
-- (noop when ids above are stable)

-- ── Roles ───────────────────────────────────────────────
INSERT INTO user_roles (id, user_id, role_id, tenant_id)
VALUES
  ('22222222-2222-2222-2222-222222222201', '11111111-1111-1111-1111-111111111101', '2fa5d3b6-d36b-4d76-97bd-318dfabc9b3e', NULL),
  ('22222222-2222-2222-2222-222222222202', '11111111-1111-1111-1111-111111111102', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '660e8400-e29b-41d4-a716-446655440001'),
  ('22222222-2222-2222-2222-222222222203', '11111111-1111-1111-1111-111111111103', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '660e8400-e29b-41d4-a716-446655440001'),
  ('22222222-2222-2222-2222-222222222204', '11111111-1111-1111-1111-111111111104', '184f8918-e8dc-4661-bce4-02526497df4f', '660e8400-e29b-41d4-a716-446655440001'),
  ('22222222-2222-2222-2222-222222222205', '11111111-1111-1111-1111-111111111105', '0f9f8831-aee0-4b96-a1d6-87d02f2faa7d', '660e8400-e29b-41d4-a716-446655440001')
ON CONFLICT (id) DO NOTHING;

-- ── Office credentials (temp_password = false) ─────────
INSERT INTO office_user_credentials (user_id, password_hash, temp_password)
VALUES
  ('11111111-1111-1111-1111-111111111101',
   '$2a$12$ba47TXxypAzQU7aZHypKr.BwJqj0jx6ad8uGLN7e3psZYmjFEAzI.', false),
  ('11111111-1111-1111-1111-111111111102',
   '$2a$12$ba47TXxypAzQU7aZHypKr.BwJqj0jx6ad8uGLN7e3psZYmjFEAzI.', false),
  ('11111111-1111-1111-1111-111111111103',
   '$2a$12$ba47TXxypAzQU7aZHypKr.BwJqj0jx6ad8uGLN7e3psZYmjFEAzI.', false),
  ('11111111-1111-1111-1111-111111111104',
   '$2a$12$ba47TXxypAzQU7aZHypKr.BwJqj0jx6ad8uGLN7e3psZYmjFEAzI.', false),
  ('11111111-1111-1111-1111-111111111105',
   '$2a$12$ba47TXxypAzQU7aZHypKr.BwJqj0jx6ad8uGLN7e3psZYmjFEAzI.', false)
ON CONFLICT (user_id) DO UPDATE SET
  password_hash = EXCLUDED.password_hash,
  temp_password = false,
  updated_at = now();

-- ── Carrier + vehicle + driver (mínimo smoke rotas) ─────
INSERT INTO carriers (
  id, tenant_id, name, legal_name, document, contact_name, phone, email,
  contracted_vehicles, seats_per_vehicle, contract_routes_count, contract_closed_value,
  currency, status
) VALUES (
  '990e8400-e29b-41d4-a716-446655440001',
  '660e8400-e29b-41d4-a716-446655440001',
  'Transportadora Smoke',
  'Transportadora Smoke LTDA',
  '22333444000155',
  'Contato Smoke',
  '+5511988880001',
  'smoke-carrier@tracking.local',
  5, 44, 10, 100000.00,
  'BRL', 'active'
)
ON CONFLICT (id) DO UPDATE SET status = 'active', updated_at = now();

INSERT INTO vehicles (
  id, tenant_id, carrier_id, license_plate, internal_code, brand, model,
  manufacture_year, passenger_capacity, status, notes
) VALUES (
  '770e8400-e29b-41d4-a716-446655440001',
  '660e8400-e29b-41d4-a716-446655440001',
  '990e8400-e29b-41d4-a716-446655440001',
  'SMK1A23',
  'F-SMOKE-01',
  'Volvo',
  'B270F',
  2022,
  44,
  'active',
  'Veículo seed para smoke'
)
ON CONFLICT (id) DO UPDATE SET status = 'active', updated_at = now();

-- Driver user + driver row (documento estável para smoke)
INSERT INTO users (id, tenant_id, name, email, phone, status)
VALUES (
  '11111111-1111-1111-1111-111111111110',
  '660e8400-e29b-41d4-a716-446655440001',
  'Motorista Smoke',
  'driver.smoke@tracking.local',
  '+5511977770001',
  'active'
)
ON CONFLICT (id) DO UPDATE SET status = 'active', updated_at = now();

INSERT INTO drivers (
  id, tenant_id, user_id, name, document, email, phone, status
) VALUES (
  '550e8400-e29b-41d4-a716-4466554400d1',
  '660e8400-e29b-41d4-a716-446655440001',
  '11111111-1111-1111-1111-111111111110',
  'Motorista Smoke',
  'SMOKEDRV999',
  'driver.smoke@tracking.local',
  '+5511977770001',
  'active'
)
ON CONFLICT (id) DO UPDATE SET status = 'active', updated_at = now();

COMMIT;

-- Login office smoke:
--   platform@tracking.local / DevPass123!
--   dev@tracking.local / DevPass123!
--   renata@tracking.local / DevPass123!
--   carlos@tracking.local / DevPass123!
--   marcos@tracking.local / DevPass123!
