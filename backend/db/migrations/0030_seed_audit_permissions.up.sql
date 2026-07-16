-- Module 20 — RBAC: read audit trail; export (not platform_operations).

INSERT INTO permissions (code, description) VALUES
    ('audit.read', 'Consultar trilha de auditoria'),
    ('audit.export', 'Solicitar exportação da trilha de auditoria')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'tenant_admin' AND p.code IN ('audit.read', 'audit.export')
ON CONFLICT (role_id, permission_id) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'platform_admin' AND p.code IN ('audit.read', 'audit.export')
ON CONFLICT (role_id, permission_id) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'platform_operations' AND p.code = 'audit.read'
ON CONFLICT (role_id, permission_id) DO NOTHING;
