-- RN-01.1 / §01.1: split tenant write permissions into create (platform-only)
-- and manage (platform_admin + tenant_admin). tenant.update is kept as an alias
-- for tenant.manage during transition so older clients/tests keep working.

INSERT INTO permissions (code, description) VALUES
    ('tenant.create', 'Criar tenant (apenas plataforma)'),
    ('tenant.manage', 'Editar tenant e configurações')
ON CONFLICT (code) DO NOTHING;

-- platform_admin: gains both tenant.create and tenant.manage (already has
-- tenant.read + tenant.update from migration 0002).
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'platform_admin'
  AND p.code IN ('tenant.create', 'tenant.manage')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- tenant_admin: gains tenant.manage only (cannot create new tenants).
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'tenant_admin'
  AND p.code = 'tenant.manage'
ON CONFLICT (role_id, permission_id) DO NOTHING;
