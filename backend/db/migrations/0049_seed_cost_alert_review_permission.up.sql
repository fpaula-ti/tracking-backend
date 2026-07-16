INSERT INTO permissions (code, description) VALUES
    ('cost.alert.review', 'Revisar alertas de consumo anômalo (km/L)')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r
CROSS JOIN permissions p
WHERE r.name IN ('tenant_admin', 'operations', 'finance')
  AND p.code = 'cost.alert.review'
ON CONFLICT DO NOTHING;
