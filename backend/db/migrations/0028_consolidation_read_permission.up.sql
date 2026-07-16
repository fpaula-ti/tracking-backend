-- Permission for listing consolidation runs and results (GET APIs, module 13).
INSERT INTO permissions (code, description) VALUES
    ('consolidation.read', 'Ver consolidações e resultados')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'tenant_admin' AND p.code = 'consolidation.read'
ON CONFLICT (role_id, permission_id) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'route_manager' AND p.code = 'consolidation.read'
ON CONFLICT (role_id, permission_id) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'finance' AND p.code = 'consolidation.read'
ON CONFLICT (role_id, permission_id) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'operations' AND p.code = 'consolidation.read'
ON CONFLICT (role_id, permission_id) DO NOTHING;
