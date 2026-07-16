-- Revoga acesso do platform_admin a dados de negócio de tenants.
-- Política: platform_admin só gere Tenants e provisiona o 1º tenant_admin (módulo 02 / módulo 18 RN-18.4).
-- Defesa em profundidade: além do middleware RequireTenantScope, removemos permissões do RBAC seed.

WITH platform AS (
  SELECT id AS role_id FROM roles WHERE name = 'platform_admin'
),
allowed AS (
  SELECT id AS permission_id
  FROM permissions
  WHERE code IN (
    -- Tenants / plataforma
    'tenant.read', 'tenant.update', 'tenant.create', 'tenant.manage',
    -- Provisionamento de usuários de escritório (criar 1º tenant_admin)
    'user.create', 'user.read', 'user.update', 'user.deactivate'
  )
)
DELETE FROM role_permissions rp
USING platform p
WHERE rp.role_id = p.role_id
  AND rp.permission_id NOT IN (SELECT permission_id FROM allowed);

