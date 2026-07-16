INSERT INTO permissions (code, description) VALUES
    ('occurrence.read', 'Visualizar ocorrências operacionais'),
    ('occurrence.manage', 'Gerir ocorrências operacionais')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r
CROSS JOIN permissions p
WHERE r.name IN ('tenant_admin', 'operations', 'finance', 'route_manager', 'viewer')
  AND p.code = 'occurrence.read'
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r
CROSS JOIN permissions p
WHERE r.name IN ('tenant_admin', 'operations', 'finance')
  AND p.code = 'occurrence.manage'
ON CONFLICT DO NOTHING;
