-- Module 14 — permission simulation.request (create/list/patch simulations)

INSERT INTO permissions (code, description) VALUES
    ('simulation.request', 'Solicitar e gerir simulações de rotas')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'tenant_admin' AND p.code = 'simulation.request'
ON CONFLICT (role_id, permission_id) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'route_manager' AND p.code = 'simulation.request'
ON CONFLICT (role_id, permission_id) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'finance' AND p.code = 'simulation.request'
ON CONFLICT (role_id, permission_id) DO NOTHING;
