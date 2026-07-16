-- M03 / RN-03 actors: permissions for Clients (worksites/factories) management.
-- Mirrors `docs/modulos/03-gestao-clientes-fabricas/modulo-clientes-fabricas.md` §3.

INSERT INTO permissions (code, description) VALUES
  ('client.read',   'Ver clientes (fábricas / locais de trabalho)'),
  ('client.create', 'Criar clientes'),
  ('client.update', 'Editar clientes'),
  ('client.manage', 'Gerir clientes (ativar/desativar)')
ON CONFLICT (code) DO NOTHING;

-- tenant_admin: CRUD + manage status
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'tenant_admin'
  AND p.code IN ('client.read', 'client.create', 'client.update', 'client.manage')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- route_manager: create/update + read (no manage status)
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'route_manager'
  AND p.code IN ('client.read', 'client.create', 'client.update')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- finance: read-only
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'finance'
  AND p.code IN ('client.read')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- viewer: read-only
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'viewer'
  AND p.code IN ('client.read')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- platform_admin: NÃO recebe acesso a dados de negócio do tenant (política de plataforma).
-- Provisionamento do 1º tenant_admin ocorre via /api/v1/users com permissões user.* (ver migration 0002 e 0023).

